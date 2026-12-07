//
//  axobserver_darwin.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "axobserver.h"
#import "nativelog.h"

#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#import <Foundation/Foundation.h>
#include <errno.h>
#include <pthread.h>
#include <signal.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <string.h>

#pragma mark - Go bridge

// Forwards one notification to Go (//export in axobserver.go). Runs on the
// observer run loop thread, so O(1) work only, no AX calls, no blocking. notif
// is the notification name, for debug logging.
extern void handleAXObserverNotification(const char *notif);

#pragma mark - The watched application

// The single watched process. NeruObserverWatch replaces it and
// NeruObserverUnwatch clears it. Read and written on the run loop thread via
// neruRunOnLoop, except the occupancy checks, which run on the control queue
// after the marshalled block completes.
typedef struct {
	AXObserverRef observer;
	AXUIElementRef appElement;
	int pid;
} NeruWatchedApp;

static NeruWatchedApp gWatchedApp;

#pragma mark - Leak counters

static _Atomic long gLiveObservers = 0;
static _Atomic long gLiveAppElements = 0;

long NeruObserverLiveObserverCount(void) { return atomic_load(&gLiveObservers); }

long NeruObserverLiveAppElementCount(void) { return atomic_load(&gLiveAppElements); }

#pragma mark - Run-loop thread

static pthread_t gThread;
static CFRunLoopRef gRunLoop = NULL;                // retained while the thread runs
static CFRunLoopSourceRef gKeepAlive = NULL;        // keeps the loop from exiting when idle
static CFRunLoopObserverRef gEntryObserver = NULL;  // signals gReady on loop entry
static dispatch_semaphore_t gReady = NULL;
static int gRunning = 0;

// Runs block on the run loop thread and waits. All AX create, register and
// release calls and run loop source changes go through here, serialized with
// the observer callbacks. Runs inline if the loop isn't up or the caller is
// the loop thread.
static void neruRunOnLoop(void (^block)(void)) {
	if (gRunLoop == NULL || CFRunLoopGetCurrent() == gRunLoop) {
		block();

		return;
	}

	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	CFRunLoopPerformBlock(gRunLoop, kCFRunLoopDefaultMode, ^{
		block();
		dispatch_semaphore_signal(done);
	});
	CFRunLoopWakeUp(gRunLoop);
	dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
}

// No-op source that keeps CFRunLoopRun blocked with no observers attached.
// The thread exits only on CFRunLoopStop.
static void neruKeepAlivePerform(void *info) { (void)info; }

// Fires once on run loop entry so thread start returns once the loop runs.
static void neruLoopEntered(CFRunLoopObserverRef observer, CFRunLoopActivity activity, void *info) {
	(void)observer;
	(void)activity;
	(void)info;
	dispatch_semaphore_signal(gReady);
}

static void *neruThreadMain(void *arg) {
	(void)arg;

	@autoreleasepool {
		pthread_setname_np("com.neru.axobserver");

		CFRunLoopRef rl = CFRunLoopGetCurrent();

		CFRunLoopSourceContext ctx;
		memset(&ctx, 0, sizeof(ctx));
		ctx.perform = neruKeepAlivePerform;
		gKeepAlive = CFRunLoopSourceCreate(kCFAllocatorDefault, 0, &ctx);
		CFRunLoopAddSource(rl, gKeepAlive, kCFRunLoopDefaultMode);

		// Retained so other threads can add or remove sources and stop it.
		// CFRunLoopGetCurrent doesn't return an owned reference.
		gRunLoop = (CFRunLoopRef)CFRetain(rl);

		gEntryObserver = CFRunLoopObserverCreate(kCFAllocatorDefault, kCFRunLoopEntry, false, 0, neruLoopEntered, NULL);
		CFRunLoopAddObserver(rl, gEntryObserver, kCFRunLoopDefaultMode);

		CFRunLoopRun();

		CFRunLoopRemoveObserver(rl, gEntryObserver, kCFRunLoopDefaultMode);
		CFRelease(gEntryObserver);
		gEntryObserver = NULL;
		CFRunLoopRemoveSource(rl, gKeepAlive, kCFRunLoopDefaultMode);
		CFRelease(gKeepAlive);
		gKeepAlive = NULL;
	}

	return NULL;
}

// Starts the run loop thread if needed and blocks until the loop is live.
static void neruStartThreadIfNeeded(void) {
	if (gRunning) {
		return;
	}

	gReady = dispatch_semaphore_create(0);
	gRunning = 1;

	if (pthread_create(&gThread, NULL, neruThreadMain, NULL) != 0) {
		// gReady will never be signaled. Stay stopped so NeruObserverWatch
		// fails cleanly and doesn't block forever on the wait below.
		gRunning = 0;
		gReady = NULL;

		return;
	}

	dispatch_semaphore_wait(gReady, DISPATCH_TIME_FOREVER);
	gReady = NULL;
}

// Stops and joins the run loop thread when nothing is watched. Control queue
// only, never inside neruRunOnLoop, since joining from the loop thread
// deadlocks.
static void neruStopThreadIfIdle(void) {
	if (!gRunning || gWatchedApp.observer != NULL) {
		return;
	}

	CFRunLoopStop(gRunLoop);
	CFRunLoopWakeUp(gRunLoop);
	pthread_join(gThread, NULL);

	CFRelease(gRunLoop);
	gRunLoop = NULL;
	gRunning = 0;
}

#pragma mark - Callback (runs on the run-loop thread)

static void neruObserverCallback(
    AXObserverRef observer, AXUIElementRef element, CFStringRef notification, CFDictionaryRef info, void *refcon) {
	(void)observer;
	(void)element;
	(void)info;
	(void)refcon;

	char nameBuf[128];
	const char *name = "";
	if (notification != NULL && CFStringGetCString(notification, nameBuf, sizeof(nameBuf), kCFStringEncodingUTF8)) {
		name = nameBuf;
	}

	handleAXObserverNotification(name);
}

#pragma mark - Watched notifications

// Notifications registered on the application element. Descendants bubble up
// to it. Covers structural UI changes plus the web content signals Chromium
// and Firefox post, since they emit no plain "created" notification. Keep
// AXValueChanged and similar out. They fire on every value update (a clock, a
// progress bar) and would wake the observer constantly.
//
// Literal strings so the array is a compile time constant (the SDK's kAX*
// symbols are runtime externs). Standard names match AXNotificationConstants.h:
// https://developer.apple.com/documentation/applicationservices/axnotificationconstants_h/miscellaneous_defines
// AXLoadComplete, AXLiveRegionChanged, AXLiveRegionCreated and AXExpandedChanged
// have no public constant. Browser engines post them.
static const CFStringRef gNotificationNames[] = {
    CFSTR("AXCreated"),           CFSTR("AXUIElementDestroyed"),
    CFSTR("AXLayoutChanged"),     CFSTR("AXWindowCreated"),
    CFSTR("AXWindowMoved"),       CFSTR("AXWindowResized"),
    CFSTR("AXLoadComplete"),      CFSTR("AXMenuOpened"),
    CFSTR("AXMenuClosed"),        CFSTR("AXFocusedUIElementChanged"),
    CFSTR("AXLiveRegionChanged"), CFSTR("AXLiveRegionCreated"),
    CFSTR("AXExpandedChanged"),   CFSTR("AXRowExpanded"),
    CFSTR("AXRowCollapsed"),      CFSTR("AXElementBusyChanged"),
};

static const int gNotificationNameCount = (int)(sizeof(gNotificationNames) / sizeof(gNotificationNames[0]));

// Whether pid is still alive, so teardown can skip unregister IPC to an
// exited process. Signal 0 only checks existence and permission.
static int neruProcessAlive(int pid) { return kill(pid, 0) == 0 || errno != ESRCH; }

#pragma mark - Watch / unwatch (watched-app mutations run on the run-loop thread)

// Tears down one observer. Removes its run loop source, unregisters the
// notifications if the process is alive, and releases everything. Names the
// app never accepted return a harmless not registered error. Bails on the
// first gone or wedged error, so a hung app costs one messaging timeout total.
static void neruTeardownOnLoop(NeruWatchedApp watched) {
	CFRunLoopRemoveSource(gRunLoop, AXObserverGetRunLoopSource(watched.observer), kCFRunLoopDefaultMode);

	if (neruProcessAlive(watched.pid)) {
		for (int i = 0; i < gNotificationNameCount; i++) {
			AXError removeErr =
			    AXObserverRemoveNotification(watched.observer, watched.appElement, gNotificationNames[i]);
			if (removeErr == kAXErrorInvalidUIElement || removeErr == kAXErrorCannotComplete) {
				break;
			}
		}
	}

	CFRelease(watched.observer);
	atomic_fetch_sub(&gLiveObservers, 1);
	CFRelease(watched.appElement);
	atomic_fetch_sub(&gLiveAppElements, 1);
}

// Switches the watched app to pid. Installs the new observer before tearing
// down the old one, so the loop never has zero observers mid-switch. On
// failure nothing is watched, so a retry starts clean.
static int neruWatchOnLoop(int pid, float messagingTimeout) {
	// Same pid is a no-op success, so callers can re-point on every refresh.
	if (gWatchedApp.observer != NULL && gWatchedApp.pid == pid) {
		return 1;
	}

	NeruWatchedApp prev = gWatchedApp;
	int hadPrev = gWatchedApp.observer != NULL;

	gWatchedApp.observer = NULL;
	gWatchedApp.appElement = NULL;
	gWatchedApp.pid = 0;

	AXUIElementRef appEl = AXUIElementCreateApplication((pid_t)pid);
	if (appEl == NULL) {
		if (hadPrev) {
			neruTeardownOnLoop(prev);
		}

		return 0;
	}
	atomic_fetch_add(&gLiveAppElements, 1);

	// Bounds this app's sync AX calls (register here, unregister in teardown)
	// so a wedged app can't hang the observer thread. Scoped to this element.
	if (messagingTimeout > 0) {
		AXUIElementSetMessagingTimeout(appEl, messagingTimeout);
	}

	AXObserverRef observer = NULL;
	AXError createErr = AXObserverCreateWithInfoCallback((pid_t)pid, neruObserverCallback, &observer);
	if (createErr != kAXErrorSuccess || observer == NULL) {
		CFRelease(appEl);
		atomic_fetch_sub(&gLiveAppElements, 1);

		if (hadPrev) {
			neruTeardownOnLoop(prev);
		}

		return 0;
	}
	atomic_fetch_add(&gLiveObservers, 1);

	int registered = 0;
	int fatal = 0;
	for (int i = 0; i < gNotificationNameCount; i++) {
		AXError addErr = AXObserverAddNotification(observer, appEl, gNotificationNames[i], NULL);
		if (addErr == kAXErrorSuccess || addErr == kAXErrorNotificationAlreadyRegistered) {
			registered++;
		} else if (addErr == kAXErrorInvalidUIElement || addErr == kAXErrorCannotComplete) {
			// App gone or wedged. Abort the whole watch, a partial set is
			// unreliable.
			fatal = 1;
			break;
		}
		// Keep going on kAXErrorNotificationUnsupported and other soft failures.
	}

	if (fatal || registered == 0) {
		CFRelease(observer);
		atomic_fetch_sub(&gLiveObservers, 1);
		CFRelease(appEl);
		atomic_fetch_sub(&gLiveAppElements, 1);

		if (hadPrev) {
			neruTeardownOnLoop(prev);
		}

		return 0;
	}

	CFRunLoopAddSource(gRunLoop, AXObserverGetRunLoopSource(observer), kCFRunLoopDefaultMode);

	gWatchedApp.observer = observer;
	gWatchedApp.appElement = appEl;
	gWatchedApp.pid = pid;

	if (hadPrev) {
		neruTeardownOnLoop(prev);
	}

	return 1;
}

#pragma mark - Control queue

// Serial queue for every watch and unwatch. Each makes AX calls that can
// take a messaging timeout apiece, and the mode handler calls in under its
// lock, so queuing keeps that lock from waiting on another app. Serial order
// also pairs a watch with its unwatch. The thread globals above are only
// touched on this queue.
static dispatch_queue_t neruControlQueue(void) {
	static dispatch_queue_t queue;
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		queue = dispatch_queue_create("com.neru.axobserver.control", DISPATCH_QUEUE_SERIAL);
	});

	return queue;
}

// Pid of the focused app, or 0 if unresolved or Neru. Checks for Neru first,
// since an AX query to Neru's own process runs AppKit code that aborts off the
// main thread. Uses the default messaging timeout because setting one on the
// system wide element sets it process wide. Control queue.
static int neruFocusedAppPID(void) {
	@autoreleasepool {
		// Neru in front (alert or permission prompt) is never watched.
		NSRunningApplication *front = [NSWorkspace sharedWorkspace].frontmostApplication;
		if (front == nil || front.processIdentifier == getpid()) {
			return 0;
		}

		AXUIElementRef systemWide = AXUIElementCreateSystemWide();
		if (systemWide == NULL) {
			return 0;
		}

		AXUIElementRef focusedApp = NULL;
		AXError err =
		    AXUIElementCopyAttributeValue(systemWide, kAXFocusedApplicationAttribute, (CFTypeRef *)&focusedApp);
		CFRelease(systemWide);
		if (err != kAXErrorSuccess || focusedApp == NULL) {
			return 0;
		}

		pid_t pid = 0;
		AXError pidErr = AXUIElementGetPid(focusedApp, &pid);
		CFRelease(focusedApp);
		if (pidErr != kAXErrorSuccess || pid <= 0 || pid == getpid()) {
			return 0;
		}

		return (int)pid;
	}
}

// Runs on the control queue.
static int neruWatchOnControl(int pid, float messagingTimeout) {
	if (pid <= 0) {
		return 0;
	}

	neruStartThreadIfNeeded();

	if (!gRunning) {
		return 0;
	}

	__block int ok = 0;
	neruRunOnLoop(^{
		ok = neruWatchOnLoop(pid, messagingTimeout);
	});

	neruStopThreadIfIdle();

	return ok;
}

// Runs on the control queue.
static void neruUnwatchOnControl(void) {
	if (!gRunning) {
		return;
	}

	neruRunOnLoop(^{
		if (gWatchedApp.observer == NULL) {
			return;
		}

		NeruWatchedApp watched = gWatchedApp;
		gWatchedApp.observer = NULL;
		gWatchedApp.appElement = NULL;
		gWatchedApp.pid = 0;

		neruTeardownOnLoop(watched);
	});

	neruStopThreadIfIdle();
}

#pragma mark - Entry points

void NeruObserverWatchFocusedAsync(float messagingTimeout) {
	dispatch_async(neruControlQueue(), ^{
		int pid = neruFocusedAppPID();
		if (pid <= 0) {
			NeruLog(NeruLogLevelDebug, @"Focused application is unresolved or is Neru, keeping the UI watch", nil);
			return;
		}
		if (!neruWatchOnControl(pid, messagingTimeout)) {
			NeruLog(NeruLogLevelDebug, @"UI watch failed", [NSString stringWithFormat:@"pid=%d", pid]);
		}
	});
}

void NeruObserverUnwatchAsync(void) {
	dispatch_async(neruControlQueue(), ^{
		neruUnwatchOnControl();
	});
}

int NeruObserverWatch(int pid, float messagingTimeout) {
	__block int ok = 0;
	dispatch_sync(neruControlQueue(), ^{
		ok = neruWatchOnControl(pid, messagingTimeout);
	});

	return ok;
}

void NeruObserverUnwatch(void) {
	dispatch_sync(neruControlQueue(), ^{
		neruUnwatchOnControl();
	});
}

int NeruObserverThreadRunning(void) {
	__block int running = 0;
	dispatch_sync(neruControlQueue(), ^{
		running = gRunning;
	});

	return running;
}
