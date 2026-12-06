//
//  keytiming_darwin.m
//  Neru
//
//  Copyright © 2026 Neru. All rights reserved.
//

#import "keytiming.h"

#import <Foundation/Foundation.h>
#import <stdatomic.h>
#import <time.h>

extern void neruKeyTimingReport(
    int kind, uint64_t eventNs, uint64_t entryNs, uint64_t queuedNs, uint64_t handledNs, uint64_t renderedNs);

// Report kinds, matching the kind neruKeyTimingReport takes in Go.
enum { kKindModeKey = 0, kKindHotkey = 1 };

// A hotkey older than this when the overlay comes up did not bring it up.
static const uint64_t kActivationWindowNs = 5ull * NSEC_PER_SEC;

static atomic_bool gKeyTimingEnabled = false;

// The rest is touched on the main thread only.
static NeruKeyStamp gCurrentStamp;
static NeruKeyStamp gHotkeyStamp;
static bool gRenderRequested = false;
static bool gFrameBuilt = false;
static bool gFrameHasContent = false;
static uint64_t gLastFrameNs = 0;
static bool gActivationPending = false;
static NeruKeyStamp gActivationStamp;
static uint64_t gActivationShownNs;
static bool gReportPending = false;
static uint64_t gPendingEventNs, gPendingEntryNs, gPendingQueuedNs, gPendingHandledNs;

// Core Animation commits the run loop's transaction from a run loop observer
// of order 2000000, and paints the layers that asked for it during that commit.
// The key timing observer runs one order later.
static const CFIndex kAfterCoreAnimationCommit = 2000001;
static CFRunLoopObserverRef gCommitObserver;

static bool keyTimingEnabled(void) { return atomic_load_explicit(&gKeyTimingEnabled, memory_order_relaxed); }

static void frameCommitted(void) {
	if (!gFrameBuilt)
		return;

	bool hasContent = gFrameHasContent;
	gFrameBuilt = false;
	gFrameHasContent = false;
	gLastFrameNs = NeruKeyTimingNow();

	// The window comes up before the mode draws into it, so its first frame is
	// usually empty.
	if (gActivationPending && hasContent) {
		gActivationPending = false;
		neruKeyTimingReport(
		    kKindHotkey, gActivationStamp.eventNs, gActivationStamp.entryNs, 0, gActivationShownNs, gLastFrameNs);
	}

	if (!gReportPending)
		return;

	gReportPending = false;
	neruKeyTimingReport(
	    kKindModeKey, gPendingEventNs, gPendingEntryNs, gPendingQueuedNs, gPendingHandledNs, gLastFrameNs);
}

void NeruSetKeyTimingEnabled(bool enabled) {
	atomic_store(&gKeyTimingEnabled, enabled);
	if (!enabled)
		return;

	dispatch_async(dispatch_get_main_queue(), ^{
		if (gCommitObserver)
			return;

		gCommitObserver = CFRunLoopObserverCreateWithHandler(
		    kCFAllocatorDefault, kCFRunLoopBeforeWaiting | kCFRunLoopExit, true, kAfterCoreAnimationCommit,
		    ^(CFRunLoopObserverRef observer, CFRunLoopActivity activity) {
			    frameCommitted();
		    });
		CFRunLoopAddObserver(CFRunLoopGetMain(), gCommitObserver, kCFRunLoopCommonModes);
	});
}

uint64_t NeruKeyTimingNow(void) { return clock_gettime_nsec_np(CLOCK_UPTIME_RAW); }

void NeruKeyTimingNoteEvent(CGEventType type, CGEventRef event) {
	if (!keyTimingEnabled())
		return;

	if (type != kCGEventKeyDown) {
		gCurrentStamp = (NeruKeyStamp){0};
		return;
	}

	gCurrentStamp.eventNs = CGEventGetTimestamp(event);
	gCurrentStamp.entryNs = NeruKeyTimingNow();
}

NeruKeyStamp NeruKeyTimingTake(void) { return gCurrentStamp; }

void NeruKeyTimingNoteHotkey(CGEventRef event) {
	if (!keyTimingEnabled())
		return;

	gHotkeyStamp.eventNs = CGEventGetTimestamp(event);
	gHotkeyStamp.entryNs = NeruKeyTimingNow();
}

void NeruKeyTimingOverlayShown(void) {
	// An activation that drew nothing, such as scroll, must not carry over
	// to the next one.
	gActivationPending = false;

	if (gHotkeyStamp.eventNs == 0)
		return;

	uint64_t now = NeruKeyTimingNow();
	if (now - gHotkeyStamp.entryNs < kActivationWindowNs) {
		gActivationPending = true;
		gActivationStamp = gHotkeyStamp;
		gActivationShownNs = now;
	}

	gHotkeyStamp = (NeruKeyStamp){0};
}

void NeruKeyTimingHandled(uint64_t eventNs, uint64_t entryNs, uint64_t queuedNs, uint64_t handledNs) {
	if (!keyTimingEnabled())
		return;

	// The main queue runs blocks in order, so this runs after every draw the
	// key sent. An idle main thread can build their frame before this arrives,
	// so a frame built since the key was queued counts as the key's.
	dispatch_async(dispatch_get_main_queue(), ^{
		if (!gRenderRequested && !gFrameBuilt) {
			uint64_t renderedNs = gLastFrameNs > queuedNs ? gLastFrameNs : 0;
			neruKeyTimingReport(kKindModeKey, eventNs, entryNs, queuedNs, handledNs, renderedNs);
			return;
		}

		// Two keys can share one frame. The later one is reported.
		gReportPending = true;
		gPendingEventNs = eventNs;
		gPendingEntryNs = entryNs;
		gPendingQueuedNs = queuedNs;
		gPendingHandledNs = handledNs;
	});
}

void NeruKeyTimingRenderRequested(void) {
	if (!keyTimingEnabled())
		return;

	gRenderRequested = true;
}

void NeruKeyTimingFrameRendered(bool hasContent) {
	gRenderRequested = false;

	if (!keyTimingEnabled())
		return;

	gFrameBuilt = true;
	gFrameHasContent = gFrameHasContent || hasContent;
}
