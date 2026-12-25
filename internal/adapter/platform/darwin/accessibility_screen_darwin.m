//
//  accessibility_screen.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "accessibility.h"
#import "accessibility_constants.h"

#import <ApplicationServices/ApplicationServices.h>
#import <Cocoa/Cocoa.h>

#pragma mark - Mission Control Detection State

// State tracking for Mission Control detection
static bool g_missionControlActive = false;
static bool g_mcDetectionEnabled = NO;                // Disabled until opted in via config
static CFAbsoluteTime g_lastDetectionTime = 0;        // CFAbsoluteTime, safe to read under the lock
static NSTimeInterval g_detectionCacheTimeout = 0.5;  // Cache for 500ms
static id g_spaceChangeObserver = nil;
static dispatch_queue_t g_detectionQueue = nil;
static dispatch_source_t g_detectionTimer = nil;

// Lock for thread-safe access to shared state
static os_unfair_lock g_stateLock = OS_UNFAIR_LOCK_INIT;

// External callback declarations
extern void handleMissionControlActivated(void);
extern void handleMissionControlDeactivated(void);

// Forward declarations
void NeruUpdateMissionControlState(void);
static bool detectMissionControlActive(void);
static void initializeMissionControlDetection(void);

/// Thread-safe getter for cached Mission Control state
/// @return true if Mission Control is active
static bool getCachedMissionControlState(void) {
	os_unfair_lock_lock(&g_stateLock);
	bool result = g_missionControlActive;
	os_unfair_lock_unlock(&g_stateLock);
	return result;
}

/// Thread-safe setter for cached Mission Control state
/// @param state New state value
static void setCachedMissionControlState(bool state) {
	os_unfair_lock_lock(&g_stateLock);
	g_missionControlActive = state;
	// CFAbsoluteTimeGetCurrent() is a plain C function, so no ObjC messaging under lock
	g_lastDetectionTime = CFAbsoluteTimeGetCurrent();
	os_unfair_lock_unlock(&g_stateLock);
}

/// Thread-safe getter for the detection enabled flag
/// @return true if detection is enabled
static bool isDetectionEnabled(void) {
	os_unfair_lock_lock(&g_stateLock);
	bool result = g_mcDetectionEnabled;
	os_unfair_lock_unlock(&g_stateLock);
	return result;
}

/// Thread-safe setter for the detection enabled flag
/// @param enabled New enabled state
static void setDetectionEnabled(bool enabled) {
	os_unfair_lock_lock(&g_stateLock);
	g_mcDetectionEnabled = enabled;
	os_unfair_lock_unlock(&g_stateLock);
}

/// Thread-safe cache validity check
/// @return true if cache is still valid
static bool isCacheValid(void) {
	os_unfair_lock_lock(&g_stateLock);
	if (g_lastDetectionTime == 0) {
		os_unfair_lock_unlock(&g_stateLock);
		return false;
	}

	// CFAbsoluteTimeGetCurrent() is a plain C function, so no ObjC messaging under lock
	CFAbsoluteTime now = CFAbsoluteTimeGetCurrent();
	NSTimeInterval timeSinceLastUpdate = now - g_lastDetectionTime;
	bool valid = (timeSinceLastUpdate < g_detectionCacheTimeout);

	os_unfair_lock_unlock(&g_stateLock);
	return valid;
}

#pragma mark - Scroll Functions

/// Get scroll bounds of element
/// @param element Element reference
/// @return Scroll bounds rectangle
CGRect NeruGetScrollBounds(void *element) {
	CGRect rect = CGRectZero;
	if (!element)
		return rect;

	AXUIElementRef axElement = (AXUIElementRef)element;

	CFArrayRef attributes = CFArrayCreate(
	    NULL,
	    (const void **)(CFTypeRef[]){
	        kAXPositionAttribute,
	        kAXSizeAttribute,
	    },
	    2, &kCFTypeArrayCallBacks);

	if (!attributes)
		return rect;

	CFArrayRef values = NULL;
	AXError error = AXUIElementCopyMultipleAttributeValues(axElement, attributes, 0, &values);
	CFRelease(attributes);

	if (error != kAXErrorSuccess || !values) {
		if (values)
			CFRelease(values);
		return rect;
	}

	CFIndex count = CFArrayGetCount(values);

	if (count > 0) {
		CFTypeRef positionValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 0);
		if (positionValue && CFGetTypeID(positionValue) == AXValueGetTypeID()) {
			CGPoint point;
			if (AXValueGetValue((AXValueRef)positionValue, kAXValueCGPointType, &point)) {
				rect.origin = point;
			}
		}
	}

	if (count > 1) {
		CFTypeRef sizeValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 1);
		if (sizeValue && CFGetTypeID(sizeValue) == AXValueGetTypeID()) {
			CGSize size;
			if (AXValueGetValue((AXValueRef)sizeValue, kAXValueCGSizeType, &size)) {
				rect.size = size;
			}
		}
	}

	CFRelease(values);
	return rect;
}

/// Scroll at a specific point
/// @param pos The point at which to post the scroll event
/// @param deltaX Horizontal scroll amount
/// @param deltaY Vertical scroll amount
/// @param flags CGEventFlags for modifier keys (0 for none)
/// @return 1 on success, 0 on failure
int NeruScrollAtPoint(CGPoint pos, int deltaX, int deltaY, CGEventFlags flags) {
	@autoreleasepool {
		CGEventRef scrollEvent = CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitPixel, 2, deltaY, deltaX);
		if (!scrollEvent)
			return 0;

		CGEventSetLocation(scrollEvent, pos);
		// Always set flags, even zero. A NULL-source event starts with the
		// session's current modifiers, so a plain scroll could turn into a
		// Ctrl zoom.
		CGEventSetFlags(scrollEvent, flags);
		CGEventPost(kNeruMouseEventTapLocation, scrollEvent);
		CFRelease(scrollEvent);
		return 1;
	}
}

#pragma mark - Mission Control Detection Functions

/// How long one Dock query may take before detection gives up on it.
static const float kNeruDockQueryTimeout = 0.25f;

/// macOS 27 window layers. WindowManager covers each display at the shield
/// layer for Mission Control and App Expose, and draws the Spaces bar across
/// the top at the Spaces bar layer for Mission Control alone.
static const int kNeruExposeShieldLayer = 19;
static const int kNeruSpacesBarLayer = 14;

/// Whether a WindowManager window list shows Mission Control on some display:
/// a shield covering the display and a Spaces bar along its top edge.
static bool windowListShowsMissionControl(void) {
	@autoreleasepool {
		NSArray *list = CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly, kCGNullWindowID));
		NSMutableArray<NSValue *> *shields = [NSMutableArray array];
		NSMutableArray<NSValue *> *bars = [NSMutableArray array];

		for (NSDictionary *info in list) {
			if (![info[(id)kCGWindowOwnerName] isEqualToString:@"WindowManager"]) {
				continue;
			}

			int layer = [info[(id)kCGWindowLayer] intValue];
			if (layer != kNeruExposeShieldLayer && layer != kNeruSpacesBarLayer) {
				continue;
			}

			CGRect bounds;
			if (!CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)info[(id)kCGWindowBounds], &bounds)) {
				continue;
			}

			[(layer == kNeruExposeShieldLayer ? shields : bars)
			    addObject:[NSValue valueWithRect:NSRectFromCGRect(bounds)]];
		}

		for (NSValue *shieldValue in shields) {
			CGRect shield = NSRectToCGRect(shieldValue.rectValue);
			CGDirectDisplayID display;
			uint32_t count = 0;
			if (CGGetDisplaysWithRect(shield, 1, &display, &count) != kCGErrorSuccess || count == 0 ||
			    !CGRectEqualToRect(shield, CGDisplayBounds(display))) {
				continue;
			}

			for (NSValue *barValue in bars) {
				CGRect bar = NSRectToCGRect(barValue.rectValue);
				if (CGPointEqualToPoint(bar.origin, shield.origin) && bar.size.width == shield.size.width) {
					return true;
				}
			}
		}

		return false;
	}
}

/// Whether Mission Control is up. macOS 27 shows it in the window list and
/// never in the Dock. On macOS 26 the Dock's AX tree has a child with
/// identifier "mc" then. App Expose, Show Desktop and the Apps launcher don't
/// add it. A timed-out Dock read returns the last known state.
/// @return true if Mission Control is active, false otherwise
static bool detectMissionControlActive(void) {
	static const NSOperatingSystemVersion macOS27 = {27, 0, 0};
	if ([[NSProcessInfo processInfo] isOperatingSystemAtLeastVersion:macOS27]) {
		return windowListShowsMissionControl();
	}

	@autoreleasepool {
		NSRunningApplication *dock =
		    [[NSRunningApplication runningApplicationsWithBundleIdentifier:@"com.apple.dock"] firstObject];
		if (!dock) {
			return getCachedMissionControlState();
		}

		AXUIElementRef dockElement = AXUIElementCreateApplication(dock.processIdentifier);
		if (!dockElement) {
			return getCachedMissionControlState();
		}

		AXUIElementSetMessagingTimeout(dockElement, kNeruDockQueryTimeout);

		CFArrayRef children = NULL;
		AXError childrenErr = AXUIElementCopyAttributeValue(dockElement, kAXChildrenAttribute, (CFTypeRef *)&children);
		CFRelease(dockElement);

		if (childrenErr != kAXErrorSuccess || !children) {
			return getCachedMissionControlState();
		}

		bool active = false;
		CFIndex count = CFArrayGetCount(children);

		for (CFIndex i = 0; i < count && !active; i++) {
			AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(children, i);
			AXUIElementSetMessagingTimeout(child, kNeruDockQueryTimeout);

			CFTypeRef identifier = NULL;
			AXError identifierErr = AXUIElementCopyAttributeValue(child, kAXIdentifierAttribute, &identifier);

			// No identifier means not "mc". A timeout keeps the last state.
			if (identifierErr == kAXErrorCannotComplete) {
				CFRelease(children);
				return getCachedMissionControlState();
			}

			if (identifierErr != kAXErrorSuccess || !identifier) {
				continue;
			}

			active = CFGetTypeID(identifier) == CFStringGetTypeID() &&
			         CFStringCompare((CFStringRef)identifier, CFSTR("mc"), 0) == kCFCompareEqualTo;
			CFRelease(identifier);
		}

		CFRelease(children);
		return active;
	}
}

/// Whether the window a Mission Control thumbnail stands for is on screen.
/// WindowManager names it in an undocumented "wid" attribute. It lists the
/// windows of every desktop, and only the current desktop's are on screen.
bool NeruIsElementWindowOnScreen(void *element, bool *hasWindow) {
	if (hasWindow)
		*hasWindow = false;
	if (!element)
		return false;

	CFTypeRef value = NULL;
	if (AXUIElementCopyAttributeValue((AXUIElementRef)element, CFSTR("wid"), &value) != kAXErrorSuccess || !value) {
		return false;
	}

	CGWindowID windowID = 0;
	bool isNumber = CFGetTypeID(value) == CFNumberGetTypeID() &&
	                CFNumberGetValue((CFNumberRef)value, kCFNumberSInt32Type, &windowID);
	CFRelease(value);

	if (!isNumber || windowID == 0)
		return false;

	if (hasWindow)
		*hasWindow = true;

	CFArrayRef windowIDs = CFArrayCreate(NULL, (const void **)(uintptr_t[]){windowID}, 1, NULL);
	if (!windowIDs)
		return false;

	CFArrayRef descriptions = CGWindowListCreateDescriptionFromArray(windowIDs);
	CFRelease(windowIDs);
	if (!descriptions)
		return false;

	bool onScreen = false;
	if (CFArrayGetCount(descriptions) > 0) {
		CFDictionaryRef description = (CFDictionaryRef)CFArrayGetValueAtIndex(descriptions, 0);
		CFBooleanRef isOnScreen = (CFBooleanRef)CFDictionaryGetValue(description, kCGWindowIsOnscreen);
		onScreen = isOnScreen && CFBooleanGetValue(isOnScreen);
	}

	CFRelease(descriptions);
	return onScreen;
}

/// Enable or disable Mission Control detection. Enabling starts detection
/// lazily on first use. Disabled means no timer or Dock queries run.
void NeruSetDetectMissionControlEnabled(bool enabled) {
	setDetectionEnabled(enabled);
	if (enabled && g_detectionQueue == NULL) {
		NeruUpdateMissionControlState();
	}
}

/// Update the cached Mission Control state on the detection queue
void NeruUpdateMissionControlState(void) {
	if (!isDetectionEnabled()) {
		setCachedMissionControlState(false);
		return;
	}

	if (g_detectionQueue == NULL) {
		initializeMissionControlDetection();
		if (g_detectionQueue == NULL) {
			return;
		}
	}

	dispatch_async(g_detectionQueue, ^{
		bool oldState = getCachedMissionControlState();
		bool newState = detectMissionControlActive();
		setCachedMissionControlState(newState);

		if (oldState != newState) {
			dispatch_async(dispatch_get_main_queue(), ^{
				if (newState) {
					handleMissionControlActivated();
				} else {
					handleMissionControlDeactivated();
				}
			});
		}
	});
}

/// Notification handler for space changes.
/// Triggered by NSWorkspaceActiveSpaceDidChangeNotification.
static void spaceDidChangeNotification(NSNotification *notification) {
	(void)notification;
	NeruUpdateMissionControlState();
}

/// Initialize Mission Control detection system.
/// Sets up notification observer and initial state.
static void initializeMissionControlDetection(void) {
	static dispatch_once_t onceToken;
	dispatch_once(&onceToken, ^{
		g_detectionQueue = dispatch_queue_create("com.neru.missioncontrol.detection", DISPATCH_QUEUE_SERIAL);

		// Set up space change notification observer
		NSWorkspace *workspace = [NSWorkspace sharedWorkspace];
		NSNotificationCenter *center = [workspace notificationCenter];
		g_spaceChangeObserver = [center addObserverForName:NSWorkspaceActiveSpaceDidChangeNotification
		                                            object:nil
		                                             queue:[NSOperationQueue mainQueue]
		                                        usingBlock:^(NSNotification *note) {
			                                        spaceDidChangeNotification(note);
		                                        }];

		// Poll too, since macOS 26 sends no notification when Mission Control
		// opens.
		g_detectionTimer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, g_detectionQueue);
		if (g_detectionTimer) {
			dispatch_source_set_timer(
			    g_detectionTimer, dispatch_time(DISPATCH_TIME_NOW, 1 * NSEC_PER_SEC), 1 * NSEC_PER_SEC,
			    500 * NSEC_PER_MSEC);
			dispatch_source_set_event_handler(g_detectionTimer, ^{
				if (!isDetectionEnabled()) {
					return;
				}

				bool oldState = getCachedMissionControlState();
				bool newState = detectMissionControlActive();
				setCachedMissionControlState(newState);

				if (oldState != newState) {
					dispatch_async(dispatch_get_main_queue(), ^{
						if (newState) {
							handleMissionControlActivated();
						} else {
							handleMissionControlDeactivated();
						}
					});
				}
			});
			dispatch_resume(g_detectionTimer);
		}

		// Perform initial detection silently
		dispatch_async(g_detectionQueue, ^{
			if (!isDetectionEnabled()) {
				return;
			}

			bool newState = detectMissionControlActive();
			setCachedMissionControlState(newState);
		});
	});
}

#pragma mark - Screen Functions

/// Whether Mission Control is active. Returns the cached state if under
/// 500ms old, else queries the Dock. Space changes and a timer refresh it.
/// Reference: https://stackoverflow.com/questions/12683225/osx-how-to-detect-if-mission-control-is-running
///
/// @return true if Mission Control is active, false otherwise
bool NeruIsMissionControlActive(void) {
	if (isDetectionEnabled()) {
		initializeMissionControlDetection();
	}

	// Return cached state if still valid
	if (isCacheValid()) {
		return getCachedMissionControlState();
	}

	// Only the detection queue may record a change, since it also sends the
	// event. Recording it here would lose that event.
	bool result = detectMissionControlActive();
	if (result != getCachedMissionControlState()) {
		NeruUpdateMissionControlState();
	}

	return result;
}

/// Get main screen bounds
/// @return Main screen bounds rectangle
CGRect NeruGetMainScreenBounds(void) {
	@autoreleasepool {
		NSScreen *mainScreen = [NSScreen mainScreen];
		if (!mainScreen) {
			return CGRectZero;
		}

		NSRect frame = mainScreen.frame;
		return NSRectToCGRect(frame);
	}
}

/// Get active screen bounds (screen containing cursor)
/// @return Active screen bounds rectangle
CGRect NeruGetActiveScreenBounds(void) {
	@autoreleasepool {
		NSScreen *activeScreen = NeruScreenContainingQuartzPoint(NeruGetCurrentCursorPosition());
		if (!activeScreen) {
			return CGRectZero;
		}

		// Flip the NSScreen frame (bottom-left, Y up) to CG coordinates (top-left, Y down).
		NSRect nsFrame = activeScreen.frame;
		NSScreen *primaryScreen = [[NSScreen screens] firstObject];
		CGFloat primaryScreenHeight = primaryScreen.frame.size.height;

		CGRect cgFrame;
		cgFrame.origin.x = nsFrame.origin.x;
		cgFrame.origin.y = primaryScreenHeight - (nsFrame.origin.y + nsFrame.size.height);
		cgFrame.size.width = nsFrame.size.width;
		cgFrame.size.height = nsFrame.size.height;

		return cgFrame;
	}
}

static NSScreen *NeruScreenNearestPoint(NSPoint point);

/// The screen holding point (Quartz coordinates), else the nearest one. nil
/// only with no screens. The cursor is looked up in Quartz because AppKit gives
/// a display's top pixel row to the display stacked above it.
NSScreen *NeruScreenContainingQuartzPoint(CGPoint point) {
	CGDirectDisplayID displayID = 0;
	uint32_t displayCount = 0;
	CGGetDisplaysWithPoint(point, 1, &displayID, &displayCount);

	if (displayCount > 0) {
		for (NSScreen *screen in [NSScreen screens]) {
			NSNumber *screenNumber = screen.deviceDescription[@"NSScreenNumber"];
			if (screenNumber.unsignedIntValue == displayID)
				return screen;
		}
	}

	// Off every display. Quartz and AppKit share x, and y flips about the
	// primary screen's height.
	CGFloat primaryHeight = NSScreen.screens.firstObject.frame.size.height;
	return NeruScreenNearestPoint(NSMakePoint(point.x, primaryHeight - point.y));
}

/// The screen holding point (AppKit coordinates), else the nearest one. nil
/// only with no screens.
static NSScreen *NeruScreenNearestPoint(NSPoint point) {
	NSScreen *nearest = nil;
	CGFloat nearestDistance = CGFLOAT_MAX;

	for (NSScreen *screen in [NSScreen screens]) {
		NSRect frame = screen.frame;
		if (NSPointInRect(point, frame)) {
			return screen;
		}

		CGFloat dx = MAX(MAX(NSMinX(frame) - point.x, point.x - NSMaxX(frame)), 0);
		CGFloat dy = MAX(MAX(NSMinY(frame) - point.y, point.y - NSMaxY(frame)), 0);
		CGFloat distance = dx * dx + dy * dy;
		if (distance < nearestDistance) {
			nearest = screen;
			nearestDistance = distance;
		}
	}

	return nearest;
}

/// Get every connected screen, name and bounds together, in NSScreen order.
/// @param outCount Output parameter for the number of screens returned
/// @return Array of outCount screens, or NULL when there are none
/// @note Caller must release the array with NeruFreeScreens()
NeruScreenInfo *NeruGetScreens(int *outCount) {
	@autoreleasepool {
		*outCount = 0;

		NSArray *screens = [NSScreen screens];
		if (!screens || screens.count == 0) {
			return NULL;
		}

		NeruScreenInfo *result = calloc(screens.count, sizeof(NeruScreenInfo));
		if (!result) {
			return NULL;
		}

		// Flip NSScreen frames (bottom-left, Y up) to CG coordinates (top-left, Y down).
		NSScreen *primaryScreen = [screens firstObject];
		CGFloat primaryScreenHeight = primaryScreen.frame.size.height;

		int count = 0;
		for (NSScreen *screen in screens) {
			const char *utf8 = [screen.localizedName UTF8String];

			NSRect nsFrame = screen.frame;

			CGRect cgFrame;
			cgFrame.origin.x = nsFrame.origin.x;
			cgFrame.origin.y = primaryScreenHeight - (nsFrame.origin.y + nsFrame.size.height);
			cgFrame.size.width = nsFrame.size.width;
			cgFrame.size.height = nsFrame.size.height;

			char *name = strdup(utf8 ? utf8 : "");
			if (!name) {
				continue;
			}

			result[count].name = name;
			result[count].bounds = cgFrame;
			count++;
		}

		if (count == 0) {
			free(result);
			return NULL;
		}

		*outCount = count;
		return result;
	}
}

/// Release an array returned by NeruGetScreens
void NeruFreeScreens(NeruScreenInfo *screens, int count) {
	if (!screens) {
		return;
	}

	for (int i = 0; i < count; i++) {
		free(screens[i].name);
	}

	free(screens);
}

/// Report whether the macOS Accessibility Zoom feature is currently zoomed in
/// @return true when the screen is magnified by Accessibility Zoom
/// @note Diagnostics only. Cursor positioning ignores zoom since events post at
///       kNeruMouseEventTapLocation.
bool NeruIsScreenZoomed(void) {
	@autoreleasepool {
		return UAZoomEnabled();
	}
}

/// Get current cursor position
/// @return Current cursor position
CGPoint NeruGetCurrentCursorPosition(void) {
	@autoreleasepool {
		CGEventRef event = CGEventCreate(NULL);
		if (!event) {
			return CGPointZero;
		}

		CGPoint position = CGEventGetLocation(event);
		CFRelease(event);

		return position;
	}
}
