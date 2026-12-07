//
//  appwatcher.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "accessibility.h"
#import "appwatcher.h"

#import <Carbon/Carbon.h>
#import <Cocoa/Cocoa.h>
#include <stdatomic.h>

#pragma mark - External Function Declarations

extern void handleAppLaunch(const char *appName, const char *bundleID);
extern void handleAppTerminate(const char *appName, const char *bundleID);
extern void handleAppActivate(const char *appName, const char *bundleID);
extern void handleAppDeactivate(const char *appName, const char *bundleID);
extern void handleFrontAppSwitched(const char *appName, const char *bundleID);
extern void handleMenuTrackingChanged(void);
extern void handleScreenParametersChanged(void);

/// Neru activates itself for alerts and permission prompts. Those aren't app
/// switches, so they aren't forwarded.
static BOOL isNeruProcess(NSRunningApplication *app) { return app.processIdentifier == getpid(); }

/// Last forwarded activation. When a Neru alert closes, the previous app
/// reactivates, and forwarding that would report a focus change that didn't
/// happen. Atomic since notifications can arrive off the main thread.
static _Atomic(pid_t) lastForwardedActivation = 0;

#pragma mark - App Watcher Delegate Implementation

@interface AppWatcherDelegate : NSObject
@property(nonatomic, strong) dispatch_source_t debounceTimer;
@property(nonatomic, strong) dispatch_queue_t timerQueue;
@end

@implementation AppWatcherDelegate

- (instancetype)init {
	self = [super init];
	if (self) {
		_timerQueue = dispatch_queue_create("com.neru.debounce", DISPATCH_QUEUE_SERIAL);
	}
	return self;
}

/// Handle application launch notification
/// @param notification Notification object
- (void)applicationDidLaunch:(NSNotification *)notification {
	@autoreleasepool {
		NSRunningApplication *app = notification.userInfo[NSWorkspaceApplicationKey];
		if (!app)
			return;

		// Copy strings to prevent dangling pointers across the thread boundary
		NSString *appName = app.localizedName ?: @"Unknown";
		NSString *bundleID = app.bundleIdentifier ?: @"unknown.bundle";
		char *appNameCopy = strdup([appName UTF8String]);
		char *bundleIDCopy = strdup([bundleID UTF8String]);

		// Call Go callback on main thread for consistency
		dispatch_async(dispatch_get_main_queue(), ^{
			if (appNameCopy && bundleIDCopy) {
				handleAppLaunch(appNameCopy, bundleIDCopy);
			}
			free(appNameCopy);
			free(bundleIDCopy);
		});
	}
}

/// Handle application termination notification
/// @param notification Notification object
- (void)applicationDidTerminate:(NSNotification *)notification {
	@autoreleasepool {
		NSRunningApplication *app = notification.userInfo[NSWorkspaceApplicationKey];
		if (!app)
			return;

		// Copy strings to prevent dangling pointers across the thread boundary
		NSString *appName = app.localizedName ?: @"Unknown";
		NSString *bundleID = app.bundleIdentifier ?: @"unknown.bundle";
		char *appNameCopy = strdup([appName UTF8String]);
		char *bundleIDCopy = strdup([bundleID UTF8String]);

		dispatch_async(dispatch_get_main_queue(), ^{
			if (appNameCopy && bundleIDCopy) {
				handleAppTerminate(appNameCopy, bundleIDCopy);
			}
			free(appNameCopy);
			free(bundleIDCopy);
		});
	}
}

/// Handle application activation notification
/// @param notification Notification object
- (void)applicationDidActivate:(NSNotification *)notification {
	@autoreleasepool {
		NSRunningApplication *app = notification.userInfo[NSWorkspaceApplicationKey];
		if (!app)
			return;

		if (isNeruProcess(app) ||
		    atomic_exchange(&lastForwardedActivation, app.processIdentifier) == app.processIdentifier) {
			NeruUpdateMissionControlState();
			return;
		}

		// Copy strings to prevent dangling pointers across the thread boundary
		NSString *appName = app.localizedName ?: @"Unknown";
		NSString *bundleID = app.bundleIdentifier ?: @"unknown.bundle";
		char *appNameCopy = strdup([appName UTF8String]);
		char *bundleIDCopy = strdup([bundleID UTF8String]);

		if ([NSThread isMainThread]) {
			if (appNameCopy && bundleIDCopy) {
				handleAppActivate(appNameCopy, bundleIDCopy);
			}
			free(appNameCopy);
			free(bundleIDCopy);
		} else {
			dispatch_async(dispatch_get_main_queue(), ^{
				if (appNameCopy && bundleIDCopy) {
					handleAppActivate(appNameCopy, bundleIDCopy);
				}
				free(appNameCopy);
				free(bundleIDCopy);
			});
		}

		NeruUpdateMissionControlState();
	}
}

/// Handle application deactivation notification
/// @param notification Notification object
- (void)applicationDidDeactivate:(NSNotification *)notification {
	@autoreleasepool {
		NSRunningApplication *app = notification.userInfo[NSWorkspaceApplicationKey];
		if (!app)
			return;

		// Copy strings to prevent dangling pointers across the thread boundary
		NSString *appName = app.localizedName ?: @"Unknown";
		NSString *bundleID = app.bundleIdentifier ?: @"unknown.bundle";
		char *appNameCopy = strdup([appName UTF8String]);
		char *bundleIDCopy = strdup([bundleID UTF8String]);

		dispatch_async(dispatch_get_main_queue(), ^{
			if (appNameCopy && bundleIDCopy) {
				handleAppDeactivate(appNameCopy, bundleIDCopy);
			}
			free(appNameCopy);
			free(bundleIDCopy);
		});

		NeruUpdateMissionControlState();
	}
}

/// Handle active space change notification
/// @param notification Notification object
- (void)activeSpaceDidChange:(NSNotification *)notification {
	// Treat space change as screen parameter change to trigger overlay refresh
	[self screenParametersDidChange:notification];
}

/// Handle screen parameters change notification
/// @param notification Notification object
- (void)screenParametersDidChange:(NSNotification *)notification {
	dispatch_async(self.timerQueue, ^{
		@autoreleasepool {
			// Cancel any previously scheduled debounce timer
			if (self.debounceTimer) {
				dispatch_source_cancel(self.debounceTimer);
				self.debounceTimer = nil;
			}

			// Schedule a new debounce timer that fires 500ms after the last event
			dispatch_source_t timer = dispatch_source_create(
			    DISPATCH_SOURCE_TYPE_TIMER, 0, 0, dispatch_get_global_queue(QOS_CLASS_UTILITY, 0));
			if (timer) {
				self.debounceTimer = timer;
				dispatch_source_set_timer(
				    timer, dispatch_time(DISPATCH_TIME_NOW, 500 * NSEC_PER_MSEC), DISPATCH_TIME_FOREVER,
				    50 * NSEC_PER_MSEC);
				dispatch_source_set_event_handler(timer, ^{
					handleScreenParametersChanged();
					dispatch_source_cancel(timer);

					// Clear the timer property on timerQueue to avoid a race
					dispatch_async(self.timerQueue, ^{
						if (self.debounceTimer == timer) {
							self.debounceTimer = nil;
						}
					});
				});
				dispatch_resume(timer);
			}
		}
	});
}

@end

#pragma mark - Front Application Switch (Carbon)

// The Carbon front app switch event fires whenever key focus changes process,
// including UI agents (Notification Center, Control Center, menu bar extras)
// that NSWorkspace activation misses.
static EventHandlerRef gFrontAppSwitchHandler = NULL;

static OSStatus neruFrontAppSwitched(EventHandlerCallRef call, EventRef event, void *userData) {
	(void)call;
	(void)userData;

	@autoreleasepool {
		ProcessSerialNumber psn;
		OSStatus err =
		    GetEventParameter(event, kEventParamProcessID, typeProcessSerialNumber, NULL, sizeof(psn), NULL, &psn);
		if (err != noErr) {
			return noErr;
		}

		pid_t pid = 0;
// Deprecated, but the event only has a PSN.
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
		err = GetProcessPID(&psn, &pid);
#pragma clang diagnostic pop
		if (err != noErr || pid <= 0) {
			return noErr;
		}

		NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];

		// A Neru overlay panel taking key focus isn't a switch.
		if (app == nil || isNeruProcess(app)) {
			return noErr;
		}

		NSString *appName = app.localizedName ?: @"Unknown";
		NSString *bundleID = app.bundleIdentifier ?: @"unknown.bundle";

		handleFrontAppSwitched([appName UTF8String], [bundleID UTF8String]);
	}

	return noErr;
}

#pragma mark - Menu Tracking

/// Receives HIToolbox's distributed begin and end menu tracking
/// notifications. They cover menu bar menus, status item menus, Control Center
/// and Notification Center, which fire no workspace or AX events.
@interface NeruMenuTrackingObserver : NSObject
@end

@implementation NeruMenuTrackingObserver

- (void)menuTrackingChanged:(NSNotification *)notification {
	(void)notification;
	handleMenuTrackingChanged();
}

@end

#pragma mark - UI Change Sources

// nil while the sources are off, like gFrontAppSwitchHandler. Both are main
// queue only, since the Carbon dispatcher and distributed delivery need its
// run loop.
static NeruMenuTrackingObserver *gMenuTrackingObserver = nil;

void NeruStartUIChangeSources(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gFrontAppSwitchHandler == NULL) {
			static const EventTypeSpec eventSpec = {kEventClassApplication, kEventAppFrontSwitched};
			InstallApplicationEventHandler(
			    NewEventHandlerUPP(neruFrontAppSwitched), 1, &eventSpec, NULL, &gFrontAppSwitchHandler);
		}

		if (gMenuTrackingObserver != nil) {
			return;
		}

		// HIToolbox has no public constants for these names. Deliver
		// immediately so a background agent still gets them.
		gMenuTrackingObserver = [[NeruMenuTrackingObserver alloc] init];
		NSDistributedNotificationCenter *distCenter = [NSDistributedNotificationCenter defaultCenter];
		for (NSString *name in @[
			     @"com.apple.HIToolbox.beginMenuTrackingNotification",
			     @"com.apple.HIToolbox.endMenuTrackingNotification"
		     ]) {
			[distCenter addObserver:gMenuTrackingObserver
			               selector:@selector(menuTrackingChanged:)
			                   name:name
			                 object:nil
			     suspensionBehavior:NSNotificationSuspensionBehaviorDeliverImmediately];
		}
	});
}

void NeruStopUIChangeSources(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gFrontAppSwitchHandler != NULL) {
			RemoveEventHandler(gFrontAppSwitchHandler);
			gFrontAppSwitchHandler = NULL;
		}

		if (gMenuTrackingObserver != nil) {
			[[NSDistributedNotificationCenter defaultCenter] removeObserver:gMenuTrackingObserver];
			gMenuTrackingObserver = nil;
		}
	});
}

int NeruUIChangeSourcesInstalled(void) {
	__block int installed = 0;
	dispatch_sync(dispatch_get_main_queue(), ^{
		installed = (gFrontAppSwitchHandler != NULL) + (gMenuTrackingObserver != nil);
	});

	return installed;
}

#pragma mark - App Watcher Functions

static AppWatcherDelegate *delegate = nil;
static dispatch_queue_t watcherQueue = nil;

/// Start the application watcher
void NeruStartAppWatcher(void) {
	static dispatch_once_t onceToken;
	dispatch_once(&onceToken, ^{
		watcherQueue = dispatch_queue_create("com.neru.appwatcher", DISPATCH_QUEUE_SERIAL);
	});

	dispatch_sync(watcherQueue, ^{
		if (delegate != nil)
			return;

		delegate = [[AppWatcherDelegate alloc] init];

		NSWorkspace *workspace = [NSWorkspace sharedWorkspace];
		NSNotificationCenter *center = [workspace notificationCenter];

		// Register workspace notification observers
		[center addObserver:delegate
		           selector:@selector(applicationDidLaunch:)
		               name:NSWorkspaceDidLaunchApplicationNotification
		             object:nil];

		[center addObserver:delegate
		           selector:@selector(applicationDidTerminate:)
		               name:NSWorkspaceDidTerminateApplicationNotification
		             object:nil];

		[center addObserver:delegate
		           selector:@selector(applicationDidActivate:)
		               name:NSWorkspaceDidActivateApplicationNotification
		             object:nil];

		[center addObserver:delegate
		           selector:@selector(applicationDidDeactivate:)
		               name:NSWorkspaceDidDeactivateApplicationNotification
		             object:nil];

		[center addObserver:delegate
		           selector:@selector(activeSpaceDidChange:)
		               name:NSWorkspaceActiveSpaceDidChangeNotification
		             object:nil];

		// Observe screen parameter changes (display add/remove, resolution changes)
		[[NSNotificationCenter defaultCenter] addObserver:delegate
		                                         selector:@selector(screenParametersDidChange:)
		                                             name:NSApplicationDidChangeScreenParametersNotification
		                                           object:nil];

		// Sync the cached Mission Control state. With detection off (the
		// default) this just resets it to false.
		NeruUpdateMissionControlState();
	});
}

/// Stop the application watcher
void NeruStopAppWatcher(void) {
	if (watcherQueue == nil)
		return;

	dispatch_sync(watcherQueue, ^{
		if (delegate == nil)
			return;

		// Cancel the pending debounce timer before tearing down
		dispatch_sync(delegate.timerQueue, ^{
			if (delegate.debounceTimer) {
				dispatch_source_cancel(delegate.debounceTimer);
				delegate.debounceTimer = nil;
			}
		});

		// Remove all notification observers
		NSWorkspace *workspace = [NSWorkspace sharedWorkspace];
		NSNotificationCenter *center = [workspace notificationCenter];
		[center removeObserver:delegate];
		[[NSNotificationCenter defaultCenter] removeObserver:delegate];

		delegate = nil;
	});
}
