//
//  accessibility_zoom.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "accessibility.h"
#import "accessibility_constants.h"

#import <ApplicationServices/ApplicationServices.h>
#import <Cocoa/Cocoa.h>
#include <dlfcn.h>

#pragma mark - Accessibility Zoom Viewport

// With Accessibility Zoom on, only part of the display is visible. A real
// mouse at the edge pans it, synthetic events never do, so a cursor we place
// outside the viewport is invisible.
//
// UAZoomChangeFocus() is a no-op when zoom follows the pointer, so we pan
// through SkyLight's zoom SPI, resolved with dlsym. If the symbols are gone
// every entry point leaves the viewport alone.
//
// Use the per-display variants. The display-agnostic ones clamp against the
// bounding box of all displays, which leaves part of a stacked main display
// unreachable.

typedef int NeruCGSConnectionID;

typedef NeruCGSConnectionID (*NeruSLSMainConnectionIDFn)(void);

/// Reads one display's zoom viewport center, magnification and smoothing flag.
typedef CGError (*NeruSLSGetZoomParametersForDisplayFn)(
    NeruCGSConnectionID cid, CGDirectDisplayID display, CGPoint *outOrigin, double *outFactor, bool *outSmoothing);

/// Moves one display's zoom viewport. The reserved arguments are
/// undocumented. Zero matches the system's own panning.
///
/// @note smoothing is persistent user state. Pass back the value the getter
///       read, or the user's preference changes.
typedef CGError (*NeruSLSSetZoomParametersForDisplayFn)(
    NeruCGSConnectionID cid, CGDirectDisplayID display, CGPoint *origin, int smoothing, int reserved, double factor,
    double reserved2);

static NeruCGSConnectionID gNeruZoomConnection = 0;
static NeruSLSGetZoomParametersForDisplayFn gNeruGetZoomParametersForDisplay = NULL;
static NeruSLSSetZoomParametersForDisplayFn gNeruSetZoomParametersForDisplay = NULL;
static bool gNeruZoomSPIAvailable = false;

/// Resolve the SkyLight zoom SPI once
static void neruLoadZoomSPI(void) {
	static dispatch_once_t onceToken;
	dispatch_once(&onceToken, ^{
		void *skyLight = dlopen("/System/Library/PrivateFrameworks/SkyLight.framework/SkyLight", RTLD_LAZY);
		if (!skyLight)
			return;

		NeruSLSMainConnectionIDFn mainConnectionID = (NeruSLSMainConnectionIDFn)dlsym(skyLight, "SLSMainConnectionID");
		gNeruGetZoomParametersForDisplay =
		    (NeruSLSGetZoomParametersForDisplayFn)dlsym(skyLight, "SLSGetZoomParametersForDisplay");
		gNeruSetZoomParametersForDisplay =
		    (NeruSLSSetZoomParametersForDisplayFn)dlsym(skyLight, "SLSSetZoomParametersForDisplay");

		if (!mainConnectionID || !gNeruGetZoomParametersForDisplay || !gNeruSetZoomParametersForDisplay)
			return;

		gNeruZoomConnection = mainConnectionID();
		gNeruZoomSPIAvailable = true;
	});
}

/// Find the display a point falls on
/// @param point Point in global CG coordinates
/// @param outBounds Receives that display's bounds
/// @return The display, or kCGNullDirectDisplay when the point is off-screen
static CGDirectDisplayID neruDisplayForPoint(CGPoint point, CGRect *outBounds) {
	CGDirectDisplayID display = kCGNullDirectDisplay;
	uint32_t matched = 0;

	if (CGGetDisplaysWithPoint(point, 1, &display, &matched) != kCGErrorSuccess || matched == 0)
		return kCGNullDirectDisplay;

	if (outBounds)
		*outBounds = CGDisplayBounds(display);

	return display;
}

/// Read the zoom viewport of the display a point falls on
/// @param point Point in global CG coordinates
/// @param outBounds Receives the display's bounds
/// @param outOrigin Receives the viewport center in global CG coordinates
/// @param outFactor Receives the magnification factor
/// @param outSmoothing Receives the user's smoothing preference, to be passed back unchanged
/// @return The display when it is magnified, kCGNullDirectDisplay otherwise
static CGDirectDisplayID neruZoomedDisplayForPoint(
    CGPoint point, CGRect *outBounds, CGPoint *outOrigin, double *outFactor, bool *outSmoothing) {
	if (!UAZoomEnabled())
		return kCGNullDirectDisplay;

	neruLoadZoomSPI();
	if (!gNeruZoomSPIAvailable)
		return kCGNullDirectDisplay;

	CGRect bounds = CGRectZero;
	CGDirectDisplayID display = neruDisplayForPoint(point, &bounds);
	if (display == kCGNullDirectDisplay)
		return kCGNullDirectDisplay;

	CGPoint origin = CGPointZero;
	double factor = 0.0;
	bool smoothing = false;

	if (gNeruGetZoomParametersForDisplay(gNeruZoomConnection, display, &origin, &factor, &smoothing) != kCGErrorSuccess)
		return kCGNullDirectDisplay;

	// Factor 1 means this display isn't magnified, so there's nothing to pan.
	if (factor <= 1.0)
		return kCGNullDirectDisplay;

	if (outBounds)
		*outBounds = bounds;
	if (outOrigin)
		*outOrigin = origin;
	if (outFactor)
		*outFactor = factor;
	if (outSmoothing)
		*outSmoothing = smoothing;

	return display;
}

int NeruGetZoomViewportForPoint(CGPoint point, CGRect *outViewport) {
	CGRect bounds = CGRectZero;
	CGPoint origin = CGPointZero;
	double factor = 0.0;
	bool smoothing = false;

	if (neruZoomedDisplayForPoint(point, &bounds, &origin, &factor, &smoothing) == kCGNullDirectDisplay)
		return 0;

	CGFloat halfWidth = bounds.size.width / (2 * factor);
	CGFloat halfHeight = bounds.size.height / (2 * factor);

	if (outViewport)
		*outViewport = CGRectMake(origin.x - halfWidth, origin.y - halfHeight, halfWidth * 2, halfHeight * 2);

	return 1;
}

void NeruEnsureZoomViewportContainsPoint(CGPoint target) {
	CGRect bounds = CGRectZero;
	CGPoint origin = CGPointZero;
	double factor = 0.0;
	bool smoothing = false;

	CGDirectDisplayID display = neruZoomedDisplayForPoint(target, &bounds, &origin, &factor, &smoothing);
	if (display == kCGNullDirectDisplay)
		return;

	CGFloat halfWidth = bounds.size.width / (2 * factor);
	CGFloat halfHeight = bounds.size.height / (2 * factor);

	// Pan the least amount that brings the target inside, like a real mouse at
	// the edge. A visible cursor never moves the viewport. The margin is capped
	// for extreme zoom factors.
	CGFloat marginX = fmin(kNeruZoomViewportMarginPoints, halfWidth / 2);
	CGFloat marginY = fmin(kNeruZoomViewportMarginPoints, halfHeight / 2);
	CGFloat insetWidth = halfWidth - marginX;
	CGFloat insetHeight = halfHeight - marginY;

	CGPoint wanted = origin;
	if (target.x < origin.x - insetWidth)
		wanted.x = target.x + insetWidth;
	else if (target.x > origin.x + insetWidth)
		wanted.x = target.x - insetWidth;

	if (target.y < origin.y - insetHeight)
		wanted.y = target.y + insetHeight;
	else if (target.y > origin.y + insetHeight)
		wanted.y = target.y - insetHeight;

	// Clamp to the display like the window server does, so an unreachable
	// target equals the current origin and skips the SPI call.
	wanted.x = fmax(CGRectGetMinX(bounds) + halfWidth, fmin(CGRectGetMaxX(bounds) - halfWidth, wanted.x));
	wanted.y = fmax(CGRectGetMinY(bounds) + halfHeight, fmin(CGRectGetMaxY(bounds) - halfHeight, wanted.y));

	if (CGPointEqualToPoint(wanted, origin))
		return;

	// Panning drags the cursor with the viewport. Callers pan first, then
	// position the cursor.
	gNeruSetZoomParametersForDisplay(gNeruZoomConnection, display, &wanted, smoothing ? 1 : 0, 0, factor, 0.0);
}
