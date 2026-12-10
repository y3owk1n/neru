//
//  accessibility_mouse.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "accessibility.h"
#import "accessibility_constants.h"
#import "accessibility_visibility.h"

#import <Cocoa/Cocoa.h>
#import <os/lock.h>
#include <sys/time.h>

#pragma mark - Mouse Functions

/// Makes "pan the zoom viewport, then post" atomic. Hotkeys, key repeat and
/// IPC post cursor events from separate goroutines, and an interleaved pair
/// can leave the cursor outside the magnified region. Every positioned event
/// takes it, button events included, since they move the cursor too.
static os_unfair_lock mouseMoveLock = OS_UNFAIR_LOCK_INIT;

/// Pan the zoom viewport to reveal a point and post an event positioned there
/// @param event Event to post, with its location already set to position
/// @param position Position the event acts at
static void postPositionedEventLocked(CGEventRef event, CGPoint position) {
	os_unfair_lock_lock(&mouseMoveLock);

	// Go threads have no autorelease pool and posting autoreleases a CFData
	// per event. Without this they leak.
	@autoreleasepool {
		NeruEnsureZoomViewportContainsPoint(position);
		CGEventPost(kNeruMouseEventTapLocation, event);
	}

	os_unfair_lock_unlock(&mouseMoveLock);
}

/// Pan the zoom viewport to reveal a point and post a mouse move there
/// @param position Target position
/// @param eventType CGEvent type (kCGEventMouseMoved or a *MouseDragged type)
/// @param button Button the drag belongs to, ignored for kCGEventMouseMoved
static void postMouseMoveLocked(CGPoint position, CGEventType eventType, CGMouseButton button) {
	CGEventRef move = CGEventCreateMouseEvent(NULL, eventType, position, button);
	if (!move)
		return;

	CGEventSetFlags(move, 0);
	postPositionedEventLocked(move, position);
	CFRelease(move);
}

/// Post a single mouse move event
/// @param position Target position
/// @param eventType CGEvent type (kCGEventMouseMoved or a *MouseDragged type)
/// @param button Button the drag belongs to, ignored for kCGEventMouseMoved
void NeruPostMouseMoveEventWithButton(CGPoint position, CGEventType eventType, CGMouseButton button) {
	postMouseMoveLocked(position, eventType, button);
}

#pragma mark - Mouse Action Functions

/// Release a button without moving
/// @param upEvent Mouse up event type matching button
/// @param button Mouse button to release
/// @return 1 on success, 0 on failure
int NeruPerformMouseUpAtCursor(CGEventType upEvent, CGMouseButton button) {
	CGEventRef currentEvent = CGEventCreate(NULL);
	if (!currentEvent)
		return 0;

	CGPoint currentPos = CGEventGetLocation(currentEvent);
	CFRelease(currentEvent);

	CGEventRef up = CGEventCreateMouseEvent(NULL, upEvent, currentPos, button);
	if (!up)
		return 0;

	// Clear modifier flags for a clean mouse up
	CGEventSetFlags(up, 0);
	postPositionedEventLocked(up, currentPos);
	CFRelease(up);

	return 1;
}

/// Generic click at position
/// @param pos Target position
/// @param downEvent Mouse down event type
/// @param upEvent Mouse up event type
/// @param button Mouse button
/// @param restoreCursor Whether to restore cursor position after click
/// @param flags CGEventFlags for modifier keys (0 for none)
/// @return 1 on success, 0 on failure
static int performClickAtPosition(
    CGPoint pos, CGEventType downEvent, CGEventType upEvent, CGMouseButton button, bool restoreCursor,
    CGEventFlags flags) {
	// Capture original cursor position before moving
	CGPoint originalPosition = CGPointZero;
	if (restoreCursor) {
		CGEventRef currentEvent = CGEventCreate(NULL);
		if (currentEvent) {
			originalPosition = CGEventGetLocation(currentEvent);
			CFRelease(currentEvent);
		}
	}

	postMouseMoveLocked(pos, kCGEventMouseMoved, kCGMouseButtonLeft);

	CGEventRef down = CGEventCreateMouseEvent(NULL, downEvent, pos, button);
	CGEventRef up = CGEventCreateMouseEvent(NULL, upEvent, pos, button);
	if (!down || !up) {
		if (down)
			CFRelease(down);
		if (up)
			CFRelease(up);
		if (restoreCursor)
			postMouseMoveLocked(originalPosition, kCGEventMouseMoved, kCGMouseButtonLeft);
		return 0;
	}

	// Set modifier flags (0 = no modifiers for clean click)
	CGEventSetFlags(down, flags);
	CGEventSetFlags(up, flags);

	postPositionedEventLocked(down, pos);

	postPositionedEventLocked(up, pos);
	CFRelease(down);
	CFRelease(up);

	if (restoreCursor)
		postMouseMoveLocked(originalPosition, kCGEventMouseMoved, kCGMouseButtonLeft);
	return 1;
}

/// State tracking for click detection
static struct {
	CGPoint lastPosition;          ///< Last click position
	struct timeval lastClickTime;  ///< Last click time
	int clickCount;                ///< Current click count
} clickState = {0};

/// Lock guarding clickState. NeruPerformLeftClickAtPosition may be called
/// from concurrent goroutines via the CGo bridge.
static os_unfair_lock clickStateLock = OS_UNFAIR_LOCK_INIT;

/// Get current time in milliseconds
/// @return Current time in milliseconds
static long long getCurrentTimeMs(void) {
	struct timeval tv;
	gettimeofday(&tv, NULL);
	return (long long)tv.tv_sec * 1000 + tv.tv_usec / 1000;
}

/// Perform left click at position
/// @param position Target position
/// @param restoreCursor Whether to restore cursor position after click
/// @return 1 on success, 0 on failure
int NeruPerformLeftClickAtPosition(CGPoint position, bool restoreCursor, CGEventFlags flags) {
	// Capture original cursor position before moving
	CGPoint originalPosition = CGPointZero;
	if (restoreCursor) {
		CGEventRef currentEvent = CGEventCreate(NULL);
		if (currentEvent) {
			originalPosition = CGEventGetLocation(currentEvent);
			CFRelease(currentEvent);
		}
	}

	// Determine click count (single, double, triple...)
	os_unfair_lock_lock(&clickStateLock);

	long long currentTime = getCurrentTimeMs();
	long long lastTime = (long long)clickState.lastClickTime.tv_sec * 1000 + clickState.lastClickTime.tv_usec / 1000;
	long long timeDiff = currentTime - lastTime;
	double distance =
	    sqrt(pow(position.x - clickState.lastPosition.x, 2) + pow(position.y - clickState.lastPosition.y, 2));

	if (timeDiff < kNeruDoubleClickIntervalMs && distance < kNeruDoubleClickDistancePoints) {
		// Same location in quick succession, so increment the click count
		clickState.clickCount++;
	} else {
		// New click sequence
		clickState.clickCount = 1;
	}

	clickState.lastPosition = position;
	gettimeofday(&clickState.lastClickTime, NULL);

	int clickCount = clickState.clickCount;
	os_unfair_lock_unlock(&clickStateLock);

	postMouseMoveLocked(position, kCGEventMouseMoved, kCGMouseButtonLeft);

	CGEventRef down = CGEventCreateMouseEvent(NULL, kCGEventLeftMouseDown, position, kCGMouseButtonLeft);
	CGEventRef up = CGEventCreateMouseEvent(NULL, kCGEventLeftMouseUp, position, kCGMouseButtonLeft);
	if (!down || !up) {
		if (down)
			CFRelease(down);
		if (up)
			CFRelease(up);
		if (restoreCursor)
			postMouseMoveLocked(originalPosition, kCGEventMouseMoved, kCGMouseButtonLeft);
		return 0;
	}

	// Set modifier flags and click count
	CGEventSetFlags(down, flags);
	CGEventSetFlags(up, flags);

	CGEventSetIntegerValueField(down, kCGMouseEventClickState, clickCount);
	CGEventSetIntegerValueField(up, kCGMouseEventClickState, clickCount);

	postPositionedEventLocked(down, position);

	postPositionedEventLocked(up, position);
	CFRelease(down);
	CFRelease(up);

	if (restoreCursor)
		postMouseMoveLocked(originalPosition, kCGEventMouseMoved, kCGMouseButtonLeft);
	return 1;
}

/// Perform right click at position
/// @param position Target position
/// @param restoreCursor Whether to restore cursor position after click
/// @return 1 on success, 0 on failure
int NeruPerformRightClickAtPosition(CGPoint position, bool restoreCursor, CGEventFlags flags) {
	return performClickAtPosition(
	    position, kCGEventRightMouseDown, kCGEventRightMouseUp, kCGMouseButtonRight, restoreCursor, flags);
}

/// Perform middle click at position
/// @param position Target position
/// @param restoreCursor Whether to restore cursor position after click
/// @return 1 on success, 0 on failure
int NeruPerformMiddleClickAtPosition(CGPoint position, bool restoreCursor, CGEventFlags flags) {
	return performClickAtPosition(
	    position, kCGEventOtherMouseDown, kCGEventOtherMouseUp, kCGMouseButtonCenter, restoreCursor, flags);
}

/// Post a single button event at a position, after a move onto it
/// @param position Target position
/// @param moveEvent Move posted first, a held button's drag type while one is held
/// @param moveButton Button the move belongs to, ignored for kCGEventMouseMoved
/// @param buttonEvent Mouse down or up event type matching button
/// @param button Mouse button the event belongs to
/// @param flags CGEventFlags for modifier keys (0 for none)
/// @return 1 on success, 0 on failure
static int performButtonEventAtPosition(
    CGPoint position, CGEventType moveEvent, CGMouseButton moveButton, CGEventType buttonEvent, CGMouseButton button,
    CGEventFlags flags) {
	postMouseMoveLocked(position, moveEvent, moveButton);

	CGEventRef event = CGEventCreateMouseEvent(NULL, buttonEvent, position, button);
	if (!event)
		return 0;

	// Set modifier flags (0 = no modifiers for a clean press/release)
	CGEventSetFlags(event, flags);
	postPositionedEventLocked(event, position);
	CFRelease(event);

	return 1;
}

/// Perform a mouse down at position
/// @param position Target position
/// @param moveEvent Move onto position first, a held button's drag type while one is held
/// @param moveButton Button the move belongs to, ignored for kCGEventMouseMoved
/// @param downEvent Mouse down event type matching button
/// @param button Mouse button to press
/// @param flags CGEventFlags for modifier keys (0 for none)
/// @return 1 on success, 0 on failure
int NeruPerformMouseDownAtPosition(
    CGPoint position, CGEventType moveEvent, CGMouseButton moveButton, CGEventType downEvent, CGMouseButton button,
    CGEventFlags flags) {
	return performButtonEventAtPosition(position, moveEvent, moveButton, downEvent, button, flags);
}

/// Perform a mouse up at position
/// @param position Target position
/// @param moveEvent Move onto position first, a held button's drag type while one is held
/// @param moveButton Button the move belongs to, ignored for kCGEventMouseMoved
/// @param upEvent Mouse up event type matching button
/// @param button Mouse button to release
/// @param flags CGEventFlags for modifier keys (0 for none)
/// @return 1 on success, 0 on failure
int NeruPerformMouseUpAtPosition(
    CGPoint position, CGEventType moveEvent, CGMouseButton moveButton, CGEventType upEvent, CGMouseButton button,
    CGEventFlags flags) {
	return performButtonEventAtPosition(position, moveEvent, moveButton, upEvent, button, flags);
}
