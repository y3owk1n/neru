//
//  monitor_select_overlay.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "overlay.h"

#import <Cocoa/Cocoa.h>
#import <CoreText/CoreText.h>
#import <QuartzCore/QuartzCore.h>

#pragma mark - Global State

static NSMutableArray *_NeruMonitorSelectPanels = nil;

#pragma mark - Helper Functions

static NSColor *monitorSelectColorFromHex(NSString *hexString, NSColor *defaultColor) {
	if (!hexString || hexString.length == 0)
		return defaultColor;

	NSString *clean = [hexString stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceAndNewlineCharacterSet]];
	if ([clean hasPrefix:@"#"])
		clean = [clean substringFromIndex:1];
	clean = [clean lowercaseString];

	if (clean.length == 3) {
		clean = [NSString stringWithFormat:@"%c%c%c%c%c%c", [clean characterAtIndex:0], [clean characterAtIndex:0],
		                                   [clean characterAtIndex:1], [clean characterAtIndex:1],
		                                   [clean characterAtIndex:2], [clean characterAtIndex:2]];
	}

	if (clean.length != 6 && clean.length != 8)
		return defaultColor;

	unsigned long long hexValue = 0;
	NSScanner *scanner = [NSScanner scannerWithString:clean];
	if (![scanner scanHexLongLong:&hexValue])
		return defaultColor;

	CGFloat alpha = 1.0;
	if (clean.length == 8)
		alpha = ((hexValue & 0xFF000000) >> 24) / 255.0;
	CGFloat red = ((hexValue & 0x00FF0000) >> 16) / 255.0;
	CGFloat green = ((hexValue & 0x0000FF00) >> 8) / 255.0;
	CGFloat blue = (hexValue & 0x000000FF) / 255.0;

	return [NSColor colorWithRed:red green:green blue:blue alpha:alpha];
}

static NSFont *monitorSelectResolveFont(NSString *name, CGFloat size, BOOL bold) {
	if (!name || name.length == 0)
		return nil;

	NSFontManager *fm = [NSFontManager sharedFontManager];
	NSFont *font = [NSFont fontWithName:name size:size];
	if (!font) {
		NSFontTraitMask traits = bold ? NSBoldFontMask : 0;
		NSInteger weight = bold ? 9 : 5;
		font = [fm fontWithFamily:name traits:traits weight:weight size:size];
	}

	if (font && bold) {
		NSFontTraitMask actualTraits = [fm traitsOfFont:font];
		if (!(actualTraits & NSBoldFontMask)) {
			NSFont *boldFont = [fm convertFont:font toHaveTrait:NSBoldFontMask];
			NSFontTraitMask boldTraits = [fm traitsOfFont:boldFont];
			if (boldTraits & NSBoldFontMask) {
				font = boldFont;
			}
		}
	}

	return font;
}

// monitorSelectTextFrame centers text's own line box on rect, as Linux and
// Windows center text in the rects the shared layout gives.
static NSRect monitorSelectTextFrame(NSString *text, NSFont *font, NSRect rect) {
	NSSize size = [text sizeWithAttributes:@{NSFontAttributeName : font}];
	return NSMakeRect(NSMidX(rect) - size.width / 2, NSMidY(rect) - size.height / 2, size.width, size.height);
}

#pragma mark - C Interface Implementation

// Runs work on the main thread without waiting. Callers hold the mode
// handler lock, so waiting would deadlock against a main-queue callback that
// takes it. Runs inline when already on main (shutdown path).
static void runOnMain(dispatch_block_t work) {
	if ([NSThread isMainThread]) {
		work();
	} else {
		dispatch_async(dispatch_get_main_queue(), work);
	}
}

// Removes every panel. Main thread only.
static void removeMonitorSelectPanels(void) {
	for (NSPanel *panel in _NeruMonitorSelectPanels) {
		panel.contentView = nil;
		[panel orderOut:nil];
		[panel close];
	}
	[_NeruMonitorSelectPanels removeAllObjects];
}

static NSString *stringOrNil(const char *str) { return str ? @(str) : nil; }

void NeruShowMonitorSelectPanels(MonitorSelectTargetData *targets, int count, MonitorSelectStyle style) {
	// The caller frees its strings on return, so the block gets copies. Go
	// threads have no autorelease pool.
	@autoreleasepool {
		NSData *targetData =
		    targets && count > 0 ? [NSData dataWithBytes:targets length:sizeof(MonitorSelectTargetData) * count] : nil;
		NSMutableArray<NSString *> *labels = [NSMutableArray arrayWithCapacity:count];
		NSMutableArray<NSString *> *subtitles = [NSMutableArray arrayWithCapacity:count];
		for (int i = 0; targetData && i < count; i++) {
			[labels addObject:stringOrNil(targets[i].label) ?: @""];
			[subtitles addObject:stringOrNil(targets[i].subtitle) ?: @""];
		}

		NSString *backdropHex = stringOrNil(style.backdropColor);
		NSString *bgHex = stringOrNil(style.backgroundColor);
		NSString *textHex = stringOrNil(style.textColor);
		NSString *borderHex = stringOrNil(style.borderColor);
		NSString *subHex = stringOrNil(style.subtitleTextColor);
		NSString *fontFamily = stringOrNil(style.fontFamily) ?: @"";
		NSString *subFamily = stringOrNil(style.subtitleFontFamily) ?: @"";

		runOnMain(^{
			@autoreleasepool {
				if (!_NeruMonitorSelectPanels)
					_NeruMonitorSelectPanels = [[NSMutableArray alloc] init];

				removeMonitorSelectPanels();

				const MonitorSelectTargetData *copied = targetData.bytes;
				for (int i = 0; targetData && i < count; i++) {
					MonitorSelectTargetData target = copied[i];
					// Convert from CG coordinates (top-left origin) to NSScreen (bottom-left origin)
					NSScreen *primaryScreen = [[NSScreen screens] firstObject];
					CGFloat screenHeight = primaryScreen.frame.size.height;
					CGFloat nsY = screenHeight - (target.y + target.height);
					NSRect screenFrame = NSMakeRect(target.x, nsY, target.width, target.height);

					NSPanel *panel = [[NSPanel alloc]
					    initWithContentRect:screenFrame
					              styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
					                backing:NSBackingStoreBuffered
					                  defer:NO];
					panel.hidesOnDeactivate = NO;
					panel.releasedWhenClosed = NO;
					panel.title = @"neru-overlay";
					panel.animationBehavior = NSWindowAnimationBehaviorNone;
					panel.animations = @{};
					panel.alphaValue = 1.0;
					panel.level = NSScreenSaverWindowLevel;
					panel.opaque = NO;
					panel.backgroundColor = NSColor.clearColor;
					panel.ignoresMouseEvents = YES;
					panel.acceptsMouseMovedEvents = NO;
					panel.hasShadow = NO;
					panel.collectionBehavior =
					    NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorStationary |
					    NSWindowCollectionBehaviorIgnoresCycle | NSWindowCollectionBehaviorFullScreenAuxiliary;
					panel.sharingType = style.hideInScreenShare ? NSWindowSharingNone : NSWindowSharingReadOnly;

					NSRect viewFrame = NSMakeRect(0, 0, screenFrame.size.width, screenFrame.size.height);
					NSView *contentView = [[NSView alloc] initWithFrame:viewFrame];
					contentView.wantsLayer = YES;
					contentView.layer.opaque = NO;
					panel.contentView = contentView;

					// Backdrop color
					if (backdropHex.length > 0) {
						contentView.layer.backgroundColor =
						    [monitorSelectColorFromHex(backdropHex, NSColor.clearColor) CGColor];
					}

					NSString *label = labels[i];
					NSString *subtitle = subtitles[i];

					// Colors
					NSColor *bgColor = monitorSelectColorFromHex(bgHex, [NSColor colorWithWhite:0.95 alpha:0.95]);
					NSColor *textColor = monitorSelectColorFromHex(textHex, [NSColor blackColor]);
					NSColor *borderColor = monitorSelectColorFromHex(borderHex, [NSColor colorWithWhite:0.5 alpha:0.5]);

					// Go fits the sizes and lays the badge out, as on Linux and Windows
					// (manager.LayoutMonitorSelectPanel). Rects arrive top-left origin.
					CGFloat viewHeight = viewFrame.size.height;
					NSRect (^flip)(CGRect) = ^NSRect(CGRect rect) {
						return NSMakeRect(
						    rect.origin.x, viewHeight - rect.origin.y - rect.size.height, rect.size.width,
						    rect.size.height);
					};

					CGFloat fontSize = target.fontSize;
					NSFont *labelFont =
					    fontFamily.length > 0 ? monitorSelectResolveFont(fontFamily, fontSize, YES) : nil;
					if (!labelFont)
						labelFont = [NSFont boldSystemFontOfSize:fontSize];

					CGFloat subFontSize = target.subtitleFontSize;
					NSFont *subtitleFont =
					    subFamily.length > 0 ? monitorSelectResolveFont(subFamily, subFontSize, NO) : nil;
					if (!subtitleFont)
						subtitleFont = [NSFont systemFontOfSize:subFontSize];

					CGRect badgeRect = flip(target.panel);

					// Badge background (CAShapeLayer for rounded rect)
					CAShapeLayer *bgLayer = [CAShapeLayer layer];
					bgLayer.frame = contentView.layer.bounds;
					bgLayer.fillColor = bgColor.CGColor;
					if (style.borderWidth > 0) {
						bgLayer.strokeColor = borderColor.CGColor;
						bgLayer.lineWidth = style.borderWidth;
					}
					CGMutablePathRef bgPath = CGPathCreateMutable();
					CGPathAddRoundedRect(bgPath, NULL, badgeRect, target.radius, target.radius);
					bgLayer.path = bgPath;
					CGPathRelease(bgPath);
					[contentView.layer addSublayer:bgLayer];

					// Label text layer
					CATextLayer *textLayer = [CATextLayer layer];
					textLayer.string = label;
					textLayer.font = (__bridge CTFontRef)labelFont;
					textLayer.fontSize = fontSize;
					textLayer.foregroundColor = textColor.CGColor;
					textLayer.contentsScale = contentView.layer.contentsScale;
					textLayer.frame = monitorSelectTextFrame(label, labelFont, flip(target.labelRect));
					[contentView.layer addSublayer:textLayer];

					// Subtitle text layer
					if (subtitle.length > 0) {
						NSColor *subColor = monitorSelectColorFromHex(subHex, [NSColor colorWithWhite:0.3 alpha:0.8]);

						CATextLayer *subLayer = [CATextLayer layer];
						subLayer.string = subtitle;
						subLayer.font = (__bridge CTFontRef)subtitleFont;
						subLayer.fontSize = subFontSize;
						subLayer.foregroundColor = subColor.CGColor;
						subLayer.contentsScale = contentView.layer.contentsScale;
						subLayer.frame = monitorSelectTextFrame(subtitle, subtitleFont, flip(target.subtitleRect));
						[contentView.layer addSublayer:subLayer];
					}

					[panel orderFrontRegardless];
					[_NeruMonitorSelectPanels addObject:panel];
				}
			}
		});
	}
}

void NeruHideMonitorSelectPanels(void) {
	runOnMain(^{
		@autoreleasepool {
			removeMonitorSelectPanels();
		}
	});
}
