#import "vision.h"

#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <dlfcn.h>
#import <os/lock.h>

typedef CGImageRef (*CGDisplayCreateImageFunc)(CGDirectDisplayID display);

typedef struct {
	os_unfair_lock lock;
	CGImageRef image;
	BOOL timedOut;
} NeruScreenshotState;

static CGImageRef createDisplayImage(CGDirectDisplayID display) {
	static CGDisplayCreateImageFunc createImage = NULL;
	static dispatch_once_t onceToken;

	dispatch_once(&onceToken, ^{
		createImage = (CGDisplayCreateImageFunc)dlsym(RTLD_DEFAULT, "CGDisplayCreateImage");
	});

	if (createImage == NULL) {
		return NULL;
	}

	return createImage(display);
}

static SCDisplay *screenCaptureDisplayForID(CGDirectDisplayID displayID, NSArray<SCDisplay *> *displays)
    API_AVAILABLE(macos(12.3)) {
	for (SCDisplay *display in displays) {
		if (display.displayID == displayID) {
			return display;
		}
	}

	return nil;
}

static void releaseScreenshotState(NeruScreenshotState *state) {
	if (state == NULL) {
		return;
	}

	if (state->image != NULL) {
		CGImageRelease(state->image);
	}

	free(state);
}

// storeScreenshot keeps image for the waiting caller. If the wait already gave
// up, releaseScreenshotState frees it with the state.
static void storeScreenshot(NeruScreenshotState *state, CGImageRef image) {
	if (image == NULL) {
		return;
	}

	os_unfair_lock_lock(&state->lock);
	if (!state->timedOut && state->image == NULL) {
		state->image = CGImageRetain(image);
	}
	os_unfair_lock_unlock(&state->lock);
}

// defaultCaptureTimeoutMS bounds a capture whose caller set no deadline.
static const int64_t defaultCaptureTimeoutMS = 5000;

// awaitScreenshot runs start and waits up to timeoutMS. start must store any
// image via storeScreenshot and leave group exactly once. Caller owns the
// returned image.
static CGImageRef awaitScreenshot(
    int64_t timeoutMS, void (^start)(NeruScreenshotState *state, dispatch_group_t group)) {
	NeruScreenshotState *state = calloc(1, sizeof(NeruScreenshotState));
	if (state == NULL) {
		return NULL;
	}
	state->lock = OS_UNFAIR_LOCK_INIT;

	dispatch_group_t group = dispatch_group_create();
	dispatch_group_enter(group);

	start(state, group);

	dispatch_time_t timeout = dispatch_time(DISPATCH_TIME_NOW, timeoutMS * NSEC_PER_MSEC);
	if (dispatch_group_wait(group, timeout) != 0) {
		os_unfair_lock_lock(&state->lock);
		state->timedOut = YES;
		os_unfair_lock_unlock(&state->lock);

		dispatch_group_notify(group, dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
			releaseScreenshotState(state);
		});

		return NULL;
	}

	os_unfair_lock_lock(&state->lock);
	CGImageRef image = state->image;
	state->image = NULL;
	os_unfair_lock_unlock(&state->lock);

	releaseScreenshotState(state);

	return image;
}

// Fetching shareable content costs tens of ms, so the displays and Neru's own
// app are cached until the display config changes or a capture from them
// fails. The reconfiguration callback needs the main run loop. Without one only
// the failed-capture reset applies. Cached values are typed id to skip
// availability annotations.
//
// contentLock is a leaf (internal/app/modes/AGENTS.md). Hold it only for a
// pointer read or swap, never with another lock, and never call into Go.
static os_unfair_lock contentLock = OS_UNFAIR_LOCK_INIT;
static id cachedDisplays = nil;
// cachedOwnApplication is Neru's entry in the cached list, or nil.
static id cachedOwnApplication = nil;
// displaysGeneration counts resets so a lookup started before one can't cache
// a stale list.
static uint64_t displaysGeneration = 0;

// forgetShareableContent drops the cached list and starts a new generation.
// The old list is released after unlock in a separate pool so nothing
// deallocates under the lock.
static void forgetShareableContent(void) {
	@autoreleasepool {
		os_unfair_lock_lock(&contentLock);
		id previous = cachedDisplays;
		id previousOwn = cachedOwnApplication;
		cachedDisplays = nil;
		cachedOwnApplication = nil;
		displaysGeneration++;
		os_unfair_lock_unlock(&contentLock);

		previous = nil;
		previousOwn = nil;
	}
}

static void displaysReconfigured(CGDirectDisplayID display, CGDisplayChangeSummaryFlags flags, void *info) {
	(void)display;
	(void)info;
	if ((flags & kCGDisplayBeginConfigurationFlag) == 0) {
		forgetShareableContent();
	}
}

// ownApplication returns Neru's entry in content's applications, or nil.
static SCRunningApplication *ownApplication(SCShareableContent *content) API_AVAILABLE(macos(12.3)) {
	pid_t pid = getpid();
	for (SCRunningApplication *application in content.applications) {
		if (application.processID == pid) {
			return application;
		}
	}
	return nil;
}

// rememberedDisplays returns the cached list or nil, plus Neru's app entry and
// the generation to pass back to rememberDisplays.
static NSArray<SCDisplay *> *rememberedDisplays(uint64_t *generation, SCRunningApplication **own)
    API_AVAILABLE(macos(12.3)) {
	static dispatch_once_t onceToken;
	dispatch_once(&onceToken, ^{
		CGDisplayRegisterReconfigurationCallback(displaysReconfigured, NULL);
	});

	os_unfair_lock_lock(&contentLock);
	NSArray<SCDisplay *> *displays = cachedDisplays;
	*own = cachedOwnApplication;
	*generation = displaysGeneration;
	os_unfair_lock_unlock(&contentLock);

	return displays;
}

// rememberDisplays caches a freshly fetched list, unless the display
// configuration changed while it was being fetched.
static void rememberDisplays(NSArray<SCDisplay *> *displays, SCRunningApplication *own, uint64_t generation)
    API_AVAILABLE(macos(12.3)) {
	@autoreleasepool {
		NSArray<SCDisplay *> *copied = [displays copy];

		os_unfair_lock_lock(&contentLock);
		id previous = nil;
		id previousOwn = nil;
		if (generation == displaysGeneration) {
			previous = cachedDisplays;
			previousOwn = cachedOwnApplication;
			cachedDisplays = copied;
			cachedOwnApplication = own;
		}
		os_unfair_lock_unlock(&contentLock);

		previous = nil;
		previousOwn = nil;
	}
}

// captureDisplay screenshots source, a display-local rect in points, or the
// whole display for CGRectNull, at scale. Detection uses 1, copy_text's hint
// re-read uses more. Neru's own windows (when own is known) and the pointer
// are left out so neither reads back as a target.
static void captureDisplay(
    SCDisplay *display, SCRunningApplication *own, CGRect source, double scale, NeruScreenshotState *state,
    dispatch_group_t group) API_AVAILABLE(macos(14.0)) {
	SCContentFilter *filter = own != nil ? [[SCContentFilter alloc] initWithDisplay:display
	                                                          excludingApplications:@[ own ]
	                                                               exceptingWindows:@[]]
	                                     : [[SCContentFilter alloc] initWithDisplay:display excludingWindows:@[]];
	SCStreamConfiguration *config = [[SCStreamConfiguration alloc] init];
	config.showsCursor = NO;

	if (CGRectIsNull(source)) {
		config.width = CGDisplayPixelsWide(display.displayID);
		config.height = CGDisplayPixelsHigh(display.displayID);
	} else {
		config.sourceRect = source;
		config.width = (size_t)(source.size.width * scale);
		config.height = (size_t)(source.size.height * scale);
		// Without this ScreenCaptureKit only scales down, and a 2x capture of a
		// 1x display fills only the top-left quarter.
		config.scalesToFit = YES;
	}

	[SCScreenshotManager captureImageWithFilter:filter
	                              configuration:config
	                          completionHandler:^(CGImageRef image, NSError *captureError) {
		                          if (captureError == nil) {
			                          storeScreenshot(state, image);
		                          } else {
			                          forgetShareableContent();
		                          }

		                          dispatch_group_leave(group);
	                          }];
}

// captureWithScreenCaptureKit captures source (see captureDisplay) on
// displayID, from the cache or a fresh fetch. If displayID isn't listed, a
// whole-display capture takes the first display and a region capture fails,
// since its rect is local to displayID. Callers then use the display path.
static CGImageRef captureWithScreenCaptureKit(
    CGDirectDisplayID displayID, CGRect source, double scale, int64_t timeoutMS) {
	if (@available(macOS 14.0, *)) {
		uint64_t generation = 0;
		SCRunningApplication *rememberedOwn = nil;
		NSArray<SCDisplay *> *remembered = rememberedDisplays(&generation, &rememberedOwn);
		SCDisplay *rememberedDisplay = remembered != nil ? screenCaptureDisplayForID(displayID, remembered) : nil;

		return awaitScreenshot(timeoutMS, ^(NeruScreenshotState *state, dispatch_group_t group) {
			if (rememberedDisplay != nil) {
				captureDisplay(rememberedDisplay, rememberedOwn, source, scale, state, group);
				return;
			}

			[SCShareableContent
			    getShareableContentWithCompletionHandler:^(SCShareableContent *content, NSError *error) {
				    if (error != nil || content.displays.count == 0) {
					    dispatch_group_leave(group);
					    return;
				    }

				    SCRunningApplication *own = ownApplication(content);
				    rememberDisplays(content.displays, own, generation);

				    SCDisplay *display = screenCaptureDisplayForID(displayID, content.displays);
				    if (display == nil && !CGRectIsNull(source)) {
					    dispatch_group_leave(group);
					    return;
				    }

				    captureDisplay(
				        display != nil ? display : content.displays.firstObject, own, source, scale, state, group);
			    }];
		});
	}

	return NULL;
}

static CGImageRef captureDisplayImage(CGDirectDisplayID displayID, int64_t timeoutMS) {
	@autoreleasepool {
		if (@available(macOS 14.0, *)) {
			return captureWithScreenCaptureKit(displayID, CGRectNull, 1, timeoutMS);
		}

		return createDisplayImage(displayID);
	}
}

// displayContaining returns the display holding rect, else the main display.
//
// CGGetDisplaysWithRect asserts without a window server connection. Tests and
// CLI processes may not have one yet, so CGMainDisplayID opens it first.
static CGDirectDisplayID displayContaining(CGRect rect) {
	static dispatch_once_t connected;
	dispatch_once(&connected, ^{
		(void)CGMainDisplayID();
	});

	CGDirectDisplayID displays[32];
	uint32_t displayCount;
	CGError err = CGGetDisplaysWithRect(rect, 32, displays, &displayCount);
	if (err != kCGErrorSuccess || displayCount == 0) {
		return CGMainDisplayID();
	}
	return displays[0];
}

CGImageRef NeruCaptureDisplayContaining(CGRect rect, CGRect *outBounds, int64_t timeoutMS) {
	CGDirectDisplayID display = displayContaining(rect);
	if (outBounds) {
		*outBounds = CGDisplayBounds(display);
	}
	return captureDisplayImage(display, timeoutMS);
}

// NeruCaptureRect uses captureImageWithFilter with a source rect.
// +[SCScreenshotManager captureImageInRect:] is faster but leaks a CGImage and
// its IOSurface on every call.
CGImageRef NeruCaptureRect(CGRect rect, CGRect *outCaptured, int64_t timeoutMS) {
	return NeruCaptureRectAtScale(rect, 1, outCaptured, timeoutMS);
}

CGImageRef NeruCaptureRectAtScale(CGRect rect, double scale, CGRect *outCaptured, int64_t timeoutMS) {
	if (@available(macOS 14.0, *)) {
		@autoreleasepool {
			CGDirectDisplayID display = displayContaining(rect);
			CGRect bounds = CGDisplayBounds(display);
			CGRect captured = CGRectIntegral(CGRectIntersection(rect, bounds));
			if (CGRectIsEmpty(captured)) {
				return NULL;
			}

			if (outCaptured) {
				*outCaptured = captured;
			}

			CGRect source = CGRectOffset(captured, -bounds.origin.x, -bounds.origin.y);

			return captureWithScreenCaptureKit(display, source, scale, timeoutMS);
		}
	}

	return NULL;
}

CGImageRef NeruCaptureScreen(void) { return captureDisplayImage(CGMainDisplayID(), defaultCaptureTimeoutMS); }

CGContextRef NeruCreateBGRABitmapContext(
    void *data, size_t width, size_t height, size_t stride, CGColorSpaceRef space) {
	return CGBitmapContextCreate(
	    data, width, height, 8, stride, space, kCGBitmapByteOrder32Little | kCGImageAlphaPremultipliedFirst);
}

int NeruImagesEqual(CGImageRef first, CGImageRef second) {
	if (!first || !second || CGImageGetWidth(first) != CGImageGetWidth(second) ||
	    CGImageGetHeight(first) != CGImageGetHeight(second) ||
	    CGImageGetBytesPerRow(first) != CGImageGetBytesPerRow(second) ||
	    CGImageGetBitsPerPixel(first) != CGImageGetBitsPerPixel(second))
		return 0;

	CFDataRef firstData = CGDataProviderCopyData(CGImageGetDataProvider(first));
	CFDataRef secondData = CGDataProviderCopyData(CGImageGetDataProvider(second));
	int equal =
	    firstData && secondData && CFDataGetLength(firstData) == CFDataGetLength(secondData) &&
	    memcmp(CFDataGetBytePtr(firstData), CFDataGetBytePtr(secondData), (size_t)CFDataGetLength(firstData)) == 0;
	if (firstData)
		CFRelease(firstData);
	if (secondData)
		CFRelease(secondData);
	return equal;
}
