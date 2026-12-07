#import "vision.h"

#import <CoreGraphics/CoreGraphics.h>
#import <CoreText/CoreText.h>
#import <Foundation/Foundation.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <Vision/Vision.h>
#import <dlfcn.h>
#import <os/lock.h>

static VisionResult *emptyVisionResult(void) {
	VisionResult *result = malloc(sizeof(VisionResult));
	result->regions = NULL;
	result->count = 0;
	return result;
}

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

static NSArray<VNRectangleObservation *> *detectRectangles(CGImageRef image, NeruVisionConfig config) {
	VNDetectRectanglesRequest *request = [[VNDetectRectanglesRequest alloc] init];
	request.maximumObservations = config.rectangleMaxCandidates;
	request.minimumSize = config.rectangleMinSize;
	request.minimumAspectRatio = config.rectangleMinAspect;
	request.maximumAspectRatio = config.rectangleMaxAspect;

	VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:image options:@{}];
	NSError *error = nil;
	[handler performRequests:@[ request ] error:&error];
	if (error) {
		return @[];
	}
	return request.results ?: @[];
}

static NSArray<VNRecognizedTextObservation *> *detectText(CGImageRef image) {
	VNRecognizeTextRequest *request = [[VNRecognizeTextRequest alloc] init];
	request.recognitionLevel = VNRequestTextRecognitionLevelFast;
	request.usesLanguageCorrection = NO;

	VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:image options:@{}];
	NSError *error = nil;
	[handler performRequests:@[ request ] error:&error];
	if (error) {
		return @[];
	}
	return request.results ?: @[];
}

// readTextHeights are the pixel heights a one-line crop is read at. The fast
// recognizer misreads small UI text below about 80 px, and each height above
// that swaps different letters (e for 8), so the majority read usually wins.
static const CGFloat readTextHeights[] = {80, 90, 100, 110, 120};
static const size_t readTextHeightCount = sizeof(readTextHeights) / sizeof(readTextHeights[0]);

// readTextMaxLineHeight is the tallest crop read as one line. Taller crops
// (a contour hint around a panel) are read once at their own size.
static const size_t readTextMaxLineHeight = 160;

// scaledToHeight redraws image height pixels tall, keeping aspect ratio.
// Returns NULL on failure. Caller releases it.
static CGImageRef scaledToHeight(CGImageRef image, CGFloat height) {
	CGFloat scale = height / (CGFloat)CGImageGetHeight(image);
	size_t width = (size_t)ceil((CGFloat)CGImageGetWidth(image) * scale);
	CGColorSpaceRef space = CGColorSpaceCreateDeviceRGB();
	CGContextRef context =
	    CGBitmapContextCreate(NULL, width, (size_t)height, 8, 0, space, (CGBitmapInfo)kCGImageAlphaPremultipliedLast);
	CGColorSpaceRelease(space);
	if (!context) {
		return NULL;
	}

	CGContextSetInterpolationQuality(context, kCGInterpolationHigh);
	CGContextDrawImage(context, CGRectMake(0, 0, width, height), image);
	CGImageRef scaled = CGBitmapContextCreateImage(context);
	CGContextRelease(context);

	return scaled;
}

// readTextOnce reads image with the fast recognizer, top to bottom, joining
// lines with a space. Returns "" for no text.
static NSString *readTextOnce(CGImageRef image) {
	// Fast needs no model load. The accurate model's first load takes tens of
	// seconds and blocks every fast request meanwhile. Language correction
	// stays off since it turns paths, flags and identifiers into words.
	VNRecognizeTextRequest *request = [[VNRecognizeTextRequest alloc] init];
	request.recognitionLevel = VNRequestTextRecognitionLevelFast;
	request.usesLanguageCorrection = NO;

	VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:image options:@{}];
	NSError *error = nil;
	[handler performRequests:@[ request ] error:&error];
	if (error || request.results.count == 0) {
		return @"";
	}

	// Vision boxes are bottom-left origin, so the top line has the largest y.
	// Order is top to bottom, then left to right. Boxes whose middles are
	// within half the shorter height share a line.
	NSArray<VNRecognizedTextObservation *> *lines = [request.results
	    sortedArrayUsingComparator:^NSComparisonResult(VNRecognizedTextObservation *a, VNRecognizedTextObservation *b) {
		    CGFloat ay = CGRectGetMidY(a.boundingBox), by = CGRectGetMidY(b.boundingBox);
		    CGFloat sameLine = MIN(CGRectGetHeight(a.boundingBox), CGRectGetHeight(b.boundingBox)) / 2;
		    if (fabs(ay - by) > sameLine) {
			    return ay > by ? NSOrderedAscending : NSOrderedDescending;
		    }
		    return a.boundingBox.origin.x < b.boundingBox.origin.x ? NSOrderedAscending : NSOrderedDescending;
	    }];

	NSMutableArray<NSString *> *parts = [NSMutableArray arrayWithCapacity:lines.count];
	for (VNRecognizedTextObservation *line in lines) {
		NSString *text = [line topCandidates:1].firstObject.string;
		if (text.length > 0) {
			[parts addObject:text];
		}
	}

	return [parts componentsJoinedByString:@" "];
}

// readTextByVote reads image at each of readTextHeights and returns the most
// common read. Ties go to the middle height.
static NSString *readTextByVote(CGImageRef image) {
	NSMutableArray<NSString *> *reads = [NSMutableArray arrayWithCapacity:readTextHeightCount];
	for (size_t i = 0; i < readTextHeightCount; i++) {
		CGImageRef scaled = scaledToHeight(image, readTextHeights[i]);
		[reads addObject:scaled ? readTextOnce(scaled) : @""];
		CGImageRelease(scaled);
	}

	NSCountedSet<NSString *> *counts = [[NSCountedSet alloc] initWithArray:reads];
	NSString *best = reads[readTextHeightCount / 2];
	for (NSString *read in reads) {
		if ([counts countForObject:read] > [counts countForObject:best]) {
			best = read;
		}
	}

	return best;
}

char *NeruReadText(CGImageRef image) {
	if (!image || CGImageGetHeight(image) == 0) {
		return NULL;
	}

	@autoreleasepool {
		NSString *text = CGImageGetHeight(image) > readTextMaxLineHeight ? readTextOnce(image) : readTextByVote(image);
		if (text.length == 0) {
			return NULL;
		}

		return strdup(text.UTF8String);
	}
}

static CGRect visionRectToCGRect(CGRect imageBounds, CGRect normalizedRect) {
	CGFloat x = normalizedRect.origin.x * imageBounds.size.width;
	CGFloat y = (1.0 - normalizedRect.origin.y - normalizedRect.size.height) * imageBounds.size.height;
	CGFloat w = normalizedRect.size.width * imageBounds.size.width;
	CGFloat h = normalizedRect.size.height * imageBounds.size.height;
	return CGRectMake(x, y, w, h);
}

VisionResult *NeruDetectElements(CGRect screenBounds, NeruVisionConfig config) {
	@autoreleasepool {
		CGRect displayBounds;
		CGImageRef image = NeruCaptureDisplayContaining(screenBounds, &displayBounds, defaultCaptureTimeoutMS);
		if (!image) {
			return emptyVisionResult();
		}

		CGFloat imgW = (CGFloat)CGImageGetWidth(image);
		CGFloat imgH = (CGFloat)CGImageGetHeight(image);

		// Scale from image pixels to display points. CGDisplayPixelsWide can
		// return points on some systems, so trust the image.
		CGFloat scaleX = imgW / displayBounds.size.width;
		CGFloat scaleY = imgH / displayBounds.size.height;

		CGRect imgRect = CGRectMake(0, 0, imgW, imgH);

		// visionRectToCGRect turns Vision's normalized bottom-left boxes into
		// top-left image pixels. Scale to points and offset by the display
		// origin for global coordinates.
		CGFloat originX = displayBounds.origin.x;
		CGFloat originY = displayBounds.origin.y;

		// Run the Vision requests in parallel.
		dispatch_group_t group = dispatch_group_create();
		__block NSArray<VNRectangleObservation *> *rects = nil;
		__block NSArray<VNRecognizedTextObservation *> *texts = nil;

		CFRetain(image);
		if (config.detectRectangles) {
			dispatch_group_async(group, dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
				rects = detectRectangles(image, config);
			});
		}
		if (config.detectText) {
			dispatch_group_async(group, dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
				texts = detectText(image);
			});
		}
		dispatch_time_t timeout = dispatch_time(DISPATCH_TIME_NOW, (int64_t)config.requestTimeoutMS * 1000000LL);
		if (dispatch_group_wait(group, timeout) != 0) {
			dispatch_group_notify(group, dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
				CGImageRelease(image);
			});
			CGImageRelease(image);
			return emptyVisionResult();
		}
		CGImageRelease(image);

		NSMutableArray *regionList = [NSMutableArray array];

		for (VNRectangleObservation *obs in rects) {
			CGRect r = [obs boundingBox];
			CGRect pixelRect = visionRectToCGRect(imgRect, r);
			[regionList addObject:@{
				@"x" : @(originX + pixelRect.origin.x / scaleX),
				@"y" : @(originY + pixelRect.origin.y / scaleY),
				@"w" : @(pixelRect.size.width / scaleX),
				@"h" : @(pixelRect.size.height / scaleY),
				@"score" : @(obs.confidence),
				@"isText" : @(0),
				@"label" : @""
			}];
		}

		for (VNRecognizedTextObservation *obs in texts) {
			VNRecognizedText *top = [[obs topCandidates:1] firstObject];
			NSString *text = top ? top.string : @"";

			if (config.wordLevel && top && text.length > 0) {
				// Split into words.
				[text enumerateSubstringsInRange:NSMakeRange(0, text.length)
				                         options:NSStringEnumerationByWords
				                      usingBlock:^(
				                          NSString *word, NSRange wordRange, NSRange enclosingRange, BOOL *stop) {
					                      NSError *err = nil;
					                      VNRectangleObservation *wordObs = [top boundingBoxForRange:wordRange
					                                                                           error:&err];
					                      if (err != nil || wordObs == nil) {
						                      return;
					                      }
					                      CGRect wordBox = [wordObs boundingBox];
					                      if (CGRectIsEmpty(wordBox) || CGRectIsNull(wordBox)) {
						                      return;
					                      }
					                      CGRect pixelRect = visionRectToCGRect(imgRect, wordBox);
					                      [regionList addObject:@{
						                      @"x" : @(originX + pixelRect.origin.x / scaleX),
						                      @"y" : @(originY + pixelRect.origin.y / scaleY),
						                      @"w" : @(pixelRect.size.width / scaleX),
						                      @"h" : @(pixelRect.size.height / scaleY),
						                      @"score" : @(obs.confidence),
						                      @"isText" : @(1),
						                      @"label" : word
					                      }];
				                      }];
			} else {
				CGRect r = [obs boundingBox];
				CGRect pixelRect = visionRectToCGRect(imgRect, r);
				[regionList addObject:@{
					@"x" : @(originX + pixelRect.origin.x / scaleX),
					@"y" : @(originY + pixelRect.origin.y / scaleY),
					@"w" : @(pixelRect.size.width / scaleX),
					@"h" : @(pixelRect.size.height / scaleY),
					@"score" : @(obs.confidence),
					@"isText" : @(1),
					@"label" : text ?: @""
				}];
			}
		}

		VisionResult *result = malloc(sizeof(VisionResult));
		result->count = (int)[regionList count];
		result->regions = malloc(sizeof(VisionRegion) * result->count);

		for (int i = 0; i < result->count; i++) {
			NSDictionary *dict = regionList[i];
			result->regions[i].x = [dict[@"x"] doubleValue];
			result->regions[i].y = [dict[@"y"] doubleValue];
			result->regions[i].width = [dict[@"w"] doubleValue];
			result->regions[i].height = [dict[@"h"] doubleValue];
			result->regions[i].score = [dict[@"score"] doubleValue];
			result->regions[i].isText = [dict[@"isText"] intValue];
			NSString *labelStr = dict[@"label"];
			result->regions[i].label = labelStr ? strdup([labelStr UTF8String]) : NULL;
		}

		CGImageRelease(image);
		return result;
	}
}

CGImageRef NeruCaptureScreen(void) { return captureDisplayImage(CGMainDisplayID(), defaultCaptureTimeoutMS); }

void NeruFreeVisionResult(VisionResult *result) {
	if (result) {
		if (result->regions) {
			for (int i = 0; i < result->count; i++) {
				if (result->regions[i].label) {
					free(result->regions[i].label);
				}
			}
			free(result->regions);
		}
		free(result);
	}
}

CGContextRef NeruCreateBGRABitmapContext(
    void *data, size_t width, size_t height, size_t stride, CGColorSpaceRef space) {
	return CGBitmapContextCreate(
	    data, width, height, 8, stride, space, kCGBitmapByteOrder32Little | kCGImageAlphaPremultipliedFirst);
}

#pragma mark - Read lines

/// Ranges of the non-whitespace runs in text.
static NSArray<NSValue *> *tokenRanges(NSString *text) {
	NSMutableArray<NSValue *> *ranges = [NSMutableArray array];
	NSCharacterSet *space = [NSCharacterSet whitespaceAndNewlineCharacterSet];
	NSUInteger i = 0, n = text.length;
	while (i < n) {
		while (i < n && [space characterIsMember:[text characterAtIndex:i]])
			i++;
		NSUInteger start = i;
		while (i < n && ![space characterIsMember:[text characterAtIndex:i]])
			i++;
		if (i > start)
			[ranges addObject:[NSValue valueWithRange:NSMakeRange(start, i - start)]];
	}
	return ranges;
}

/// An image as 8-bit RGBA, for measuring glyphs.
typedef struct {
	uint8_t *data;
	size_t width;
	size_t height;
	size_t stride;
} NeruPixels;

/// Draws image into a buffer. Caller frees pixels.data.
static NeruPixels pixelsOf(CGImageRef image) {
	NeruPixels px = {0};
	px.width = CGImageGetWidth(image);
	px.height = CGImageGetHeight(image);
	px.stride = px.width * 4;
	px.data = calloc(px.height, px.stride);
	if (!px.data)
		return px;
	CGColorSpaceRef space = CGColorSpaceCreateDeviceRGB();
	CGContextRef context = CGBitmapContextCreate(
	    px.data, px.width, px.height, 8, px.stride, space, (CGBitmapInfo)kCGImageAlphaPremultipliedLast);
	CGColorSpaceRelease(space);
	if (!context) {
		free(px.data);
		px.data = NULL;
		return px;
	}
	CGContextDrawImage(context, CGRectMake(0, 0, px.width, px.height), image);
	CGContextRelease(context);
	return px;
}

// bordersOf searches borderReachLines word heights above and below a word. A
// row is a border when borderCoverPercent of samples across the line differ
// from the background by more than borderContrast in a channel and sit within
// borderContrast of each other. Text never does. line_pieces.go mirrors this.
static const int borderReachLines = 3;
static const int borderCoverPercent = 90;
static const int borderContrast = 12;
static const int borderSamples = 64;

static const uint8_t *pixelAt(NeruPixels px, size_t x, size_t y) { return px.data + y * px.stride + x * 4; }

static BOOL contrasts(const uint8_t *a, const uint8_t *b) {
	for (int channel = 0; channel < 3; channel++) {
		if (abs((int)a[channel] - (int)b[channel]) > borderContrast)
			return YES;
	}
	return NO;
}

enum { rawBackgroundSlots = 64 };

/// Counts color among the first rawBackgroundSlots colors seen.
static void tallyColor(uint32_t color, uint32_t *colors, int *counts, int *used) {
	for (int i = 0; i < *used; i++) {
		if (colors[i] == color) {
			counts[i]++;
			return;
		}
	}
	if (*used < rawBackgroundSlots) {
		colors[*used] = color;
		counts[*used] = 1;
		(*used)++;
	}
}

static uint32_t colorAt(NeruPixels px, long x, long y) {
	const uint8_t *p = pixelAt(px, (size_t)x, (size_t)y);
	return (uint32_t)p[0] << 16 | (uint32_t)p[1] << 8 | p[2];
}

/// Most common exact edge color of box, written to out.
static BOOL rawBackgroundOf(NeruPixels px, CGRect box, uint8_t out[3]) {
	long left = MAX((long)floor(box.origin.x) - 1, 0), top = MAX((long)floor(box.origin.y) - 1, 0);
	long right = MIN((long)ceil(CGRectGetMaxX(box)) + 1, (long)px.width);
	long bottom = MIN((long)ceil(CGRectGetMaxY(box)) + 1, (long)px.height);
	if (!px.data || right <= left || bottom <= top)
		return NO;

	uint32_t colors[rawBackgroundSlots];
	int counts[rawBackgroundSlots];
	int used = 0;
	for (long x = left; x < right; x++) {
		tallyColor(colorAt(px, x, top), colors, counts, &used);
		tallyColor(colorAt(px, x, bottom - 1), colors, counts, &used);
	}
	for (long y = top; y < bottom; y++) {
		tallyColor(colorAt(px, left, y), colors, counts, &used);
		tallyColor(colorAt(px, right - 1, y), colors, counts, &used);
	}
	int best = 0;
	for (int i = 1; i < used; i++) {
		if (counts[i] > counts[best] || (counts[i] == counts[best] && colors[i] < colors[best]))
			best = i;
	}
	out[0] = colors[best] >> 16 & 0xFF;
	out[1] = colors[best] >> 8 & 0xFF;
	out[2] = colors[best] & 0xFF;
	return YES;
}

static BOOL borderRow(NeruPixels px, long y, long left, long right, const uint8_t background[3]) {
	left = MAX(left, 0);
	right = MIN(right, (long)px.width);
	if (right <= left)
		return NO;
	long step = MAX((right - left) / borderSamples, 1);
	int samples = 0, covered = 0;
	const uint8_t *first = NULL;
	for (long x = left; x < right; x += step) {
		samples++;
		const uint8_t *p = pixelAt(px, (size_t)x, (size_t)y);
		if (!contrasts(p, background))
			continue;
		if (!first)
			first = p;
		if (!contrasts(p, first))
			covered++;
	}
	return samples > 0 && covered * 100 >= samples * borderCoverPercent;
}

/// Pixel distance from word box to the nearest border above and below, across
/// columns left to right, or 0 for none in reach.
static void bordersOf(NeruPixels px, CGRect box, long left, long right, double *above, double *below) {
	*above = 0;
	*below = 0;
	uint8_t background[3];
	if (right <= left || !rawBackgroundOf(px, box, background))
		return;
	long top = (long)floor(box.origin.y), bottom = (long)ceil(CGRectGetMaxY(box));
	long reach = borderReachLines * (bottom - top);
	for (long y = top - 1; y >= MAX(0, top - reach); y--) {
		if (borderRow(px, y, left, right, background)) {
			*above = top - y;
			break;
		}
	}
	for (long y = bottom; y < MIN((long)px.height, bottom + reach); y++) {
		if (borderRow(px, y, left, right, background)) {
			*below = y - bottom + 1;
			break;
		}
	}
}

/// Luma from 0 to 255 at x, y, top-left origin.
static int lumaAt(NeruPixels px, size_t x, size_t y) {
	const uint8_t *p = px.data + y * px.stride + x * 4;
	return (p[0] * 299 + p[1] * 587 + p[2] * 114) / 1000;
}

/// Color behind a word, the most common edge color of box at four bits a
/// channel, as 0xRRGGBB. 0 when there are no pixels.
static uint32_t backgroundOf(NeruPixels px, CGRect box) {
	if (!px.data)
		return 0;

	size_t x0 = (size_t)MAX(floor(CGRectGetMinX(box)) - 2, 0);
	size_t x1 = (size_t)MIN(ceil(CGRectGetMaxX(box)) + 2, px.width);
	size_t y0 = (size_t)MAX(floor(CGRectGetMinY(box)) - 2, 0);
	size_t y1 = (size_t)MIN(ceil(CGRectGetMaxY(box)) + 2, px.height);
	if (x1 <= x0 + 1 || y1 <= y0 + 1)
		return 0;

	uint16_t counts[1 << 12] = {0};
	uint16_t best = 0;
	for (size_t i = 0; i < 2 * (x1 - x0) + 2 * (y1 - y0); i++) {
		// Top and bottom rows, then left and right columns.
		size_t width = x1 - x0, height = y1 - y0, x, y;
		if (i < 2 * width) {
			x = x0 + i % width;
			y = i < width ? y0 : y1 - 1;
		} else {
			size_t j = i - 2 * width;
			x = j < height ? x0 : x1 - 1;
			y = y0 + j % height;
		}
		const uint8_t *p = px.data + y * px.stride + x * 4;
		uint16_t key = (uint16_t)(((p[0] >> 4) << 8) | ((p[1] >> 4) << 4) | (p[2] >> 4));
		if (counts[key] < UINT16_MAX)
			counts[key]++;
		if (counts[key] > counts[best])
			best = key;
	}

	uint32_t red = ((best >> 8) & 15) << 4, green = ((best >> 4) & 15) << 4, blue = (best & 15) << 4;
	return (red << 16) | (green << 8) | blue;
}

/// Cell of each of count glyphs in box, from the runs of ink columns. Extra
/// runs (a quote's two strokes) join across the narrowest gaps. Too few runs
/// return nil. seeds, if set, are the recognizer's character columns, and each
/// boundary snaps to the nearest blank column within window pixels. ink gets
/// the word's outer ink columns.
static NSArray<NSValue *> *glyphColumns(
    NeruPixels px, CGRect box, NSUInteger count, NSArray<NSValue *> *seeds, NSUInteger window, NSRange *ink) {
	*ink = NSMakeRange(NSNotFound, 0);
	if (!px.data || count == 0)
		return nil;

	size_t x0 = (size_t)MAX(floor(CGRectGetMinX(box)) - 2, 0);
	size_t x1 = (size_t)MIN(ceil(CGRectGetMaxX(box)) + 2, px.width);
	size_t y0 = (size_t)MAX(floor(CGRectGetMinY(box)), 0);
	size_t y1 = (size_t)MIN(ceil(CGRectGetMaxY(box)), px.height);
	if (x1 <= x0 + 1 || y1 <= y0 + 1)
		return nil;

	// Background is the most common edge luma.
	int histogram[256] = {0};
	for (size_t x = x0; x < x1; x++) {
		histogram[lumaAt(px, x, y0)]++;
		histogram[lumaAt(px, x, y1 - 1)]++;
	}
	for (size_t y = y0; y < y1; y++) {
		histogram[lumaAt(px, x0, y)]++;
		histogram[lumaAt(px, x1 - 1, y)]++;
	}
	int background = 0;
	for (int i = 1; i < 256; i++)
		if (histogram[i] > histogram[background])
			background = i;

	NSMutableArray<NSValue *> *runs = [NSMutableArray array];
	NSInteger start = -1;
	for (size_t x = x0; x <= x1; x++) {
		BOOL inked = NO;
		for (size_t y = y0; x < x1 && y < y1 && !inked; y++)
			inked = abs(lumaAt(px, x, y) - background) > 64;
		if (inked && start < 0)
			start = (NSInteger)x;
		if (!inked && start >= 0) {
			[runs addObject:[NSValue valueWithRange:NSMakeRange((NSUInteger)start, x - (NSUInteger)start)]];
			start = -1;
		}
	}
	if (runs.count == 0)
		return nil;

	NSRange first = runs.firstObject.rangeValue, last = runs.lastObject.rangeValue;
	*ink = NSMakeRange(first.location, NSMaxRange(last) - first.location);

	// Wide characters like 川 or 明 have inner gaps and 」 is narrower, so
	// neither gaps nor an even split find the boundaries. The recognizer's
	// seeds are within a point or two, so snap each to the nearest blank
	// column.
	if (seeds) {
		BOOL (^blank)(NSInteger) = ^BOOL(NSInteger x) {
			for (NSValue *run in runs)
				if (NSLocationInRange((NSUInteger)x, run.rangeValue))
					return NO;
			return YES;
		};
		NSMutableArray<NSNumber *> *edges = [NSMutableArray arrayWithObject:@(ink->location)];
		for (NSUInteger i = 1; i < seeds.count; i++) {
			NSInteger edge = (NSInteger)(NSMaxRange(seeds[i - 1].rangeValue) + seeds[i].rangeValue.location) / 2;
			for (NSInteger d = 0; d <= (NSInteger)window; d++) {
				if (blank(edge - d)) {
					edge -= d;
					break;
				}
				if (blank(edge + d)) {
					edge += d;
					break;
				}
			}
			[edges addObject:@(MAX(edge, edges.lastObject.integerValue + 1))];
		}
		[edges addObject:@(MAX((NSInteger)NSMaxRange(*ink), edges.lastObject.integerValue + 1))];
		NSMutableArray<NSValue *> *cells = [NSMutableArray arrayWithCapacity:seeds.count];
		for (NSUInteger i = 0; i < seeds.count; i++) {
			NSUInteger left = edges[i].unsignedIntegerValue;
			[cells addObject:[NSValue valueWithRange:NSMakeRange(left, edges[i + 1].unsignedIntegerValue - left)]];
		}
		return cells;
	}

	while (runs.count > count) {
		NSUInteger narrowest = 0;
		NSUInteger narrowestGap = NSUIntegerMax;
		for (NSUInteger i = 0; i + 1 < runs.count; i++) {
			NSUInteger gap = runs[i + 1].rangeValue.location - NSMaxRange(runs[i].rangeValue);
			if (gap < narrowestGap) {
				narrowestGap = gap;
				narrowest = i;
			}
		}
		NSRange a = runs[narrowest].rangeValue, b = runs[narrowest + 1].rangeValue;
		runs[narrowest] = [NSValue valueWithRange:NSMakeRange(a.location, NSMaxRange(b) - a.location)];
		[runs removeObjectAtIndex:narrowest + 1];
	}

	if (runs.count != count)
		return nil;

	// Cells run to the middle of the gaps either side, and the outer ones half
	// a gap past the ink, so neighbors meet.
	CGFloat halfGap = 1;
	if (runs.count > 1) {
		CGFloat gaps = 0;
		for (NSUInteger i = 0; i + 1 < runs.count; i++)
			gaps += runs[i + 1].rangeValue.location - NSMaxRange(runs[i].rangeValue);
		halfGap = MAX(gaps / (runs.count - 1) / 2, 1);
	}
	NSMutableArray<NSValue *> *cells = [NSMutableArray arrayWithCapacity:runs.count];
	for (NSUInteger i = 0; i < runs.count; i++) {
		NSRange run = runs[i].rangeValue;
		CGFloat left = i == 0 ? run.location - halfGap : (NSMaxRange(runs[i - 1].rangeValue) + run.location) / 2.0;
		CGFloat right =
		    i + 1 == runs.count ? NSMaxRange(run) + halfGap : (NSMaxRange(run) + runs[i + 1].rangeValue.location) / 2.0;
		[cells
		    addObject:[NSValue valueWithRange:NSMakeRange((NSUInteger)MAX(left, 0), (NSUInteger)MAX(right - left, 1))]];
	}
	return cells;
}

/// Whether c takes two cells (CJK and fullwidth forms).
static BOOL isWide(NSString *c) {
	UTF32Char u = 0;
	if (![c getBytes:&u
	             maxLength:sizeof(u)
	            usedLength:NULL
	              encoding:NSUTF32LittleEndianStringEncoding
	               options:0
	                 range:NSMakeRange(0, c.length)
	        remainingRange:NULL])
		return NO;
	return (u >= 0x1100 && u <= 0x115F) || (u >= 0x2E80 && u <= 0x303E) || (u >= 0x3041 && u <= 0x33FF) ||
	       (u >= 0x3400 && u <= 0x4DBF) || (u >= 0x4E00 && u <= 0x9FFF) || (u >= 0xA000 && u <= 0xA4CF) ||
	       (u >= 0xAC00 && u <= 0xD7A3) || (u >= 0xF900 && u <= 0xFAFF) || (u >= 0xFE30 && u <= 0xFE4F) ||
	       (u >= 0xFF00 && u <= 0xFF60) || (u >= 0xFFE0 && u <= 0xFFE6) || (u >= 0x20000 && u <= 0x3FFFD);
}

/// Recognizer's column for each character of the word at range, or nil when
/// it has no wide character and the gaps suffice.
static NSArray<NSValue *> *seedsOf(
    VNRecognizedText *text, NSRange range, NSArray<NSValue *> *characters, CGFloat imageW) {
	BOOL wide = NO;
	for (NSValue *character in characters) {
		NSRange at = NSMakeRange(range.location + character.rangeValue.location, character.rangeValue.length);
		wide = wide || isWide([text.string substringWithRange:at]);
	}
	if (!wide)
		return nil;

	NSMutableArray<NSValue *> *seeds = [NSMutableArray arrayWithCapacity:characters.count];
	for (NSValue *character in characters) {
		NSRange at = NSMakeRange(range.location + character.rangeValue.location, character.rangeValue.length);
		NSError *error = nil;
		VNRectangleObservation *box = [text boundingBoxForRange:at error:&error];
		if (error || !box)
			return nil;
		CGRect b = box.boundingBox;
		[seeds addObject:[NSValue valueWithRange:NSMakeRange(
		                                             (NSUInteger)MAX(b.origin.x * imageW, 0),
		                                             (NSUInteger)MAX(b.size.width * imageW, 1))]];
	}
	return seeds;
}

/// Whether text runs right to left, by its first letter.
static BOOL isRightToLeft(NSString *text) {
	NSCharacterSet *letters = [NSCharacterSet letterCharacterSet];
	for (NSUInteger i = 0; i < text.length; i++) {
		unichar c = [text characterAtIndex:i];
		if (![letters characterIsMember:c])
			continue;
		return (c >= 0x0590 && c <= 0x08FF) || (c >= 0xFB1D && c <= 0xFDFF) || (c >= 0xFE70 && c <= 0xFEFF);
	}
	return NO;
}

/// Ranges of text's composed characters.
static NSArray<NSValue *> *characterRanges(NSString *text) {
	NSMutableArray<NSValue *> *ranges = [NSMutableArray array];
	[text enumerateSubstringsInRange:NSMakeRange(0, text.length)
	                         options:NSStringEnumerationByComposedCharacterSequences
	                      usingBlock:^(NSString *piece, NSRange range, NSRange enclosing, BOOL *stop) {
		                      [ranges addObject:[NSValue valueWithRange:range]];
	                      }];
	return ranges;
}

/// override if set, else the first CJK language in the system's preferred
/// languages, else nil.
static NSString *wideLanguage(NSString *override) {
	if (override.length > 0)
		return override;

	for (NSString *preferred in [NSLocale preferredLanguages]) {
		NSString *tag = preferred.lowercaseString;
		if ([tag hasPrefix:@"zh-hant"] || [tag hasPrefix:@"zh-tw"] || [tag hasPrefix:@"zh-hk"] ||
		    [tag hasPrefix:@"zh-mo"] || [tag hasPrefix:@"yue"])
			return @"zh-Hant";
		if ([tag hasPrefix:@"zh"])
			return @"zh-Hans";
		if ([tag hasPrefix:@"ja"])
			return @"ja-JP";
		if ([tag hasPrefix:@"ko"])
			return @"ko-KR";
	}
	return nil;
}

/// Whether text has a two-cell character.
static BOOL hasWide(NSString *text) {
	__block BOOL wide = NO;
	[text enumerateSubstringsInRange:NSMakeRange(0, text.length)
	                         options:NSStringEnumerationByComposedCharacterSequences
	                      usingBlock:^(NSString *piece, NSRange range, NSRange enclosing, BOOL *stop) {
		                      wide = isWide(piece);
		                      *stop = wide;
	                      }];
	return wide;
}

/// Top candidate's text of an observation.
static NSString *topText(VNRecognizedTextObservation *observation) {
	return [[observation topCandidates:1] firstObject].string ?: @"";
}

/// Detected lines, each swapped for its wide-language read when only that read
/// has wide characters (Chinese read as Latin noise). Lines detection read as
/// wide stay, since the Chinese model garbles Korean and Japanese. Wide lines
/// detection missed are added. Reads overlapping by half the smaller box are
/// the same line.
static NSArray<VNRecognizedTextObservation *> *mergeWideLines(
    NSArray<VNRecognizedTextObservation *> *detected, NSArray<VNRecognizedTextObservation *> *wide) {
	NSMutableArray<VNRecognizedTextObservation *> *merged = [NSMutableArray arrayWithArray:detected ?: @[]];
	for (VNRecognizedTextObservation *line in wide) {
		if (!hasWide(topText(line)))
			continue;
		CGRect box = line.boundingBox;
		NSInteger same = -1;
		for (NSUInteger i = 0; i < merged.count; i++) {
			CGRect other = merged[i].boundingBox;
			CGRect overlap = CGRectIntersection(box, other);
			CGFloat smaller = MIN(box.size.width * box.size.height, other.size.width * other.size.height);
			if (!CGRectIsNull(overlap) && smaller > 0 && overlap.size.width * overlap.size.height >= smaller / 2) {
				same = (NSInteger)i;
				break;
			}
		}
		if (same < 0)
			[merged addObject:line];
		else if (!hasWide(topText(merged[(NSUInteger)same])))
			merged[(NSUInteger)same] = line;
	}
	return merged;
}

/// How often a read checks its cancel flag.
static const int64_t readCancelPollMS = 10;

/// Waits for group until deadline and reports whether it finished. With cancel
/// it polls every readCancelPollMS and gives up once set.
static BOOL waitForRead(dispatch_group_t group, dispatch_time_t deadline, const int *cancel) {
	if (!cancel)
		return dispatch_group_wait(group, deadline) == 0;
	while (!__atomic_load_n(cancel, __ATOMIC_ACQUIRE)) {
		dispatch_time_t slice = dispatch_time(DISPATCH_TIME_NOW, readCancelPollMS * NSEC_PER_MSEC);
		if (dispatch_group_wait(group, MIN(slice, deadline)) == 0)
			return YES;
		if (slice >= deadline)
			return NO;
	}
	return NO;
}

void NeruCancelRead(int *flag) { __atomic_store_n(flag, 1, __ATOMIC_RELEASE); }

/// Reads image like NeruReadLines by deadline. captured is the global rect the
/// image shows. Stops once *cancel is set, if cancel is non-NULL.
static NeruTextResult *readLines(
    CGImageRef image, CGRect captured, int accurate, NSString *languageOverride, dispatch_time_t deadline,
    const int *cancel) {
	@autoreleasepool {
		VNRecognizeTextRequest *request = [[VNRecognizeTextRequest alloc] init];
		request.recognitionLevel = accurate ? VNRequestTextRecognitionLevelAccurate : VNRequestTextRecognitionLevelFast;
		// Off. It turns paths, flags and identifiers into words.
		request.usesLanguageCorrection = NO;
		// Only accurate reads non-Latin script, and without a language only
		// English. Script detection reads CJK, Thai and others in any mix.
		if (@available(macOS 13.0, *))
			request.automaticallyDetectsLanguage = accurate != 0;
		request.minimumTextHeight = 0;
		NSMutableArray<VNRequest *> *requests = [NSMutableArray arrayWithObject:request];

		// Detection picks one model per line, so Chinese in an English line
		// reads as noise. A second pass with the user's CJK model plus English
		// reads those lines.
		VNRecognizeTextRequest *wide = nil;
		NSString *language = accurate ? wideLanguage(languageOverride) : nil;
		if (language) {
			wide = [[VNRecognizeTextRequest alloc] init];
			wide.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
			wide.usesLanguageCorrection = NO;
			wide.recognitionLanguages = @[ language, @"en-US" ];
			wide.minimumTextHeight = 0;
			[requests addObject:wide];
		}

		__block NSArray<VNRecognizedTextObservation *> *lines = nil;
		dispatch_group_t group = dispatch_group_create();
		CFRetain(image);
		dispatch_group_async(group, dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
			VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:image options:@{}];
			NSError *error = nil;
			[handler performRequests:requests error:&error];
			if (!error)
				lines = wide ? mergeWideLines(request.results, wide.results) : request.results;
			CGImageRelease(image);
		});
		// Cancel abandoned reads so Vision stops working on them.
		if (!waitForRead(group, deadline, cancel)) {
			for (VNRequest *pending in requests)
				[pending cancel];
			return NULL;
		}
		if (!lines)
			return NULL;

		NSMutableArray<NSDictionary *> *pieces = [NSMutableArray array];
		NeruPixels px = pixelsOf(image);
		CGFloat imageW = (CGFloat)CGImageGetWidth(image), imageH = (CGFloat)CGImageGetHeight(image);
		CGFloat toPointsX = captured.size.width / imageW, toPointsY = captured.size.height / imageH;
		int lineIndex = 0;
		for (VNRecognizedTextObservation *observation in lines) {
			VNRecognizedText *top = [[observation topCandidates:1] firstObject];
			if (!top || top.string.length == 0)
				continue;

			CGRect lineBox = observation.boundingBox;  // normalized, bottom-left origin
			long lineLeft = (long)floor(lineBox.origin.x * imageW);
			long lineRight = (long)ceil(CGRectGetMaxX(lineBox) * imageW);

			NSArray<NSValue *> *words = tokenRanges(top.string);
			for (NSUInteger wordIndex = 0; wordIndex < words.count; wordIndex++) {
				NSRange range = words[wordIndex].rangeValue;
				NSError *error = nil;
				VNRectangleObservation *box = [top boundingBoxForRange:range error:&error];
				if (error || !box)
					continue;
				CGRect b = box.boundingBox;  // normalized, bottom-left origin
				CGRect pixel = CGRectMake(
				    b.origin.x * imageW, (1.0 - b.origin.y - b.size.height) * imageH, b.size.width * imageW,
				    b.size.height * imageH);

				// Vision's word boxes overshoot the ink and its character
				// positions are approximate, so measure glyphs from pixels, or
				// at least trim the word to its ink.
				NSString *word = [top.string substringWithRange:range];
				NSArray<NSValue *> *characters = characterRanges(word);
				NSRange ink;
				// A seed can be off by up to three points either way.
				NSUInteger window = (NSUInteger)ceil(3 / toPointsX);
				NSArray<NSValue *> *glyphs =
				    glyphColumns(px, pixel, characters.count, seedsOf(top, range, characters, imageW), window, &ink);
				// Cells run left to right, so leave right to left words whole.
				if (isRightToLeft(word))
					glyphs = nil;
				uint32_t background = backgroundOf(px, pixel);
				double borderAbove = 0, borderBelow = 0;
				bordersOf(px, pixel, lineLeft, lineRight, &borderAbove, &borderBelow);
				if (ink.location != NSNotFound) {
					pixel.origin.x = ink.location;
					pixel.size.width = ink.length;
				}

				NSUInteger parts = glyphs ? characters.count : 1;
				for (NSUInteger i = 0; i < parts; i++) {
					NSString *text = glyphs ? [word substringWithRange:characters[i].rangeValue] : word;
					CGFloat x = glyphs ? glyphs[i].rangeValue.location : pixel.origin.x;
					CGFloat w = glyphs ? glyphs[i].rangeValue.length : pixel.size.width;
					[pieces addObject:@{
						@"text" : text,
						@"x" : @(captured.origin.x + x * toPointsX),
						@"y" : @(captured.origin.y + pixel.origin.y * toPointsY),
						@"w" : @(w * toPointsX),
						@"h" : @(pixel.size.height * toPointsY),
						@"line" : @(lineIndex),
						@"word" : @(wordIndex),
						@"background" : @(background),
						@"borderAbove" : @(borderAbove * toPointsY),
						@"borderBelow" : @(borderBelow * toPointsY),
					}];
				}
			}
			lineIndex++;
		}
		free(px.data);

		NeruTextResult *result = calloc(1, sizeof(NeruTextResult));
		if (!result)
			return NULL;
		if (pieces.count == 0)
			return result;

		result->pieces = calloc(pieces.count, sizeof(NeruTextPiece));
		if (!result->pieces) {
			free(result);
			return NULL;
		}
		result->count = (int)pieces.count;
		for (NSUInteger i = 0; i < pieces.count; i++) {
			NSDictionary *piece = pieces[i];
			result->pieces[i] = (NeruTextPiece){
			    .text = strdup([piece[@"text"] UTF8String]),
			    .x = [piece[@"x"] doubleValue],
			    .y = [piece[@"y"] doubleValue],
			    .width = [piece[@"w"] doubleValue],
			    .height = [piece[@"h"] doubleValue],
			    .line = [piece[@"line"] intValue],
			    .word = [piece[@"word"] intValue],
			    .background = [piece[@"background"] unsignedIntValue],
			    .borderAbove = [piece[@"borderAbove"] doubleValue],
			    .borderBelow = [piece[@"borderBelow"] doubleValue],
			};
		}
		return result;
	}
}

NeruTextResult *NeruReadLines(CGRect rect, double scale, int accurate, int64_t timeoutMS) {
	@autoreleasepool {
		// One deadline applies to the capture and the read together.
		dispatch_time_t deadline = dispatch_time(DISPATCH_TIME_NOW, timeoutMS * NSEC_PER_MSEC);
		CGRect captured = CGRectZero;
		CGImageRef image = NeruCaptureRectAtScale(rect, scale, &captured, timeoutMS);
		if (!image)
			return NULL;

		NeruTextResult *result = readLines(image, captured, accurate, nil, deadline, NULL);
		CGImageRelease(image);
		return result;
	}
}

NeruTextResult *NeruReadImageLines(
    CGImageRef image, CGRect bounds, int accurate, const char *language, int64_t timeoutMS, const int *cancel) {
	NSString *override = language && language[0] ? [NSString stringWithUTF8String:language] : nil;
	return readLines(
	    image, bounds, accurate, override, dispatch_time(DISPATCH_TIME_NOW, timeoutMS * NSEC_PER_MSEC), cancel);
}

CGImageRef NeruTextSampleImage(void) {
	@autoreleasepool {
		// One line per model Vision compiles on first use. Latin also loads
		// Cyrillic, Thai and CJK. Arabic and Devanagari each need their own.
		NSArray<NSString *> *lines = @[ @"Neru reads text", @"مرحبا بالعالم", @"नमस्ते दुनिया", @"你好世界" ];
		const size_t width = 900, lineHeight = 90, height = lineHeight * lines.count;
		CGColorSpaceRef space = CGColorSpaceCreateDeviceRGB();
		CGContextRef context =
		    CGBitmapContextCreate(NULL, width, height, 8, 0, space, (CGBitmapInfo)kCGImageAlphaPremultipliedLast);
		CGColorSpaceRelease(space);
		if (!context)
			return NULL;

		CGContextSetRGBFillColor(context, 1, 1, 1, 1);
		CGContextFillRect(context, CGRectMake(0, 0, width, height));

		// CoreText falls back to a font with each script's glyphs.
		CTFontRef font = CTFontCreateUIFontForLanguage(kCTFontUIFontSystem, 48, NULL);
		if (!font) {
			CGContextRelease(context);
			return NULL;
		}
		CGColorRef black = CGColorCreateGenericGray(0, 1);
		NSDictionary *attributes = @{
			(__bridge NSString *)kCTFontAttributeName : (__bridge id)font,
			(__bridge NSString *)kCTForegroundColorAttributeName : (__bridge id)black,
		};
		for (NSUInteger index = 0; index < lines.count; index++) {
			NSAttributedString *text = [[NSAttributedString alloc] initWithString:lines[index] attributes:attributes];
			CTLineRef line = CTLineCreateWithAttributedString((__bridge CFAttributedStringRef)text);
			// Bottom-left origin, so the first line goes highest.
			CGContextSetTextPosition(context, 20, (CGFloat)(height - (index + 1) * lineHeight + 25));
			CTLineDraw(line, context);
			CFRelease(line);
		}
		CGColorRelease(black);
		CFRelease(font);

		CGImageRef image = CGBitmapContextCreateImage(context);
		CGContextRelease(context);
		return image;
	}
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

void NeruFreeTextResult(NeruTextResult *result) {
	if (!result)
		return;
	for (int i = 0; i < result->count; i++)
		free(result->pieces[i].text);
	free(result->pieces);
	free(result);
}
