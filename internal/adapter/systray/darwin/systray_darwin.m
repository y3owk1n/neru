//
//  systray.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//
//  This implementation lives here (not in platform/darwin/) because CGo only
//  compiles .m files co-located with the Go package that contains `import "C"`.
//  The header stays in platform/darwin/ with the other macOS headers.

#import "../../platform/darwin/systray.h"

#import <Cocoa/Cocoa.h>

#pragma mark - External Function Declarations

extern void systray_menu_item_selected(int menuId);
extern void systray_on_ready(void);
extern void systray_on_exit(void);

#pragma mark - Static State

static BOOL _showSystray = YES;
static BOOL _exitCalled = NO;

#pragma mark - App Delegate

@interface AppDelegate : NSObject <NSApplicationDelegate, NSMenuDelegate>
@property(strong) NSStatusItem *statusItem;
@property(strong) NSMenu *menu;
@end

@implementation AppDelegate

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
	if (_showSystray) {
		self.statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
		self.menu = [[NSMenu alloc] init];
		[self.menu setAutoenablesItems:NO];
		[self.menu setDelegate:self];
		[self.statusItem setMenu:self.menu];
		[self.statusItem.button setImagePosition:NSImageOnly];
	}

	systray_on_ready();
}

- (void)applicationWillTerminate:(NSNotification *)notification {
	if (!_exitCalled) {
		_exitCalled = YES;
		systray_on_exit();
	}
}

- (void)itemClicked:(id)sender {
	NSMenuItem *item = (NSMenuItem *)sender;
	systray_menu_item_selected((int)[item tag]);
}

@end

#pragma mark - Native Loop Functions

AppDelegate *appDelegate;

void internalNativeLoop(void) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		appDelegate = [[AppDelegate alloc] init];
		[NSApp setDelegate:appDelegate];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
		[NSApp run];
	}
}

void NeruNativeLoop(void) {
	_showSystray = YES;
	internalNativeLoop();
}

void NeruNativeLoopHeadless(void) {
	_showSystray = NO;
	internalNativeLoop();
}

void NeruQuit(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (!_exitCalled) {
			_exitCalled = YES;
			systray_on_exit();
		}

		[NSApp stop:nil];

		// stop: only takes effect on the next loop iteration, so post a dummy
		// event to wake the loop.
		NSEvent *event = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
		                                    location:NSZeroPoint
		                               modifierFlags:0
		                                   timestamp:0
		                                windowNumber:0
		                                     context:nil
		                                     subtype:0
		                                       data1:0
		                                       data2:0];
		if (event) {
			[NSApp postEvent:event atStart:YES];
		}
	});
}

#pragma mark - Status Item Functions

void NeruSetIcon(const char *iconBytes, int length, bool isTemplate) {
	// Copy now so the caller can free its buffer on return.
	NSData *data = [NSData dataWithBytes:iconBytes length:length];

	dispatch_async(dispatch_get_main_queue(), ^{
		NSImage *image = [[NSImage alloc] initWithData:data];

		// Menu bar icons are 22x22 points (44x44 @2x). Set it so the PNG's
		// pixel size doesn't matter.
		[image setSize:NSMakeSize(22, 22)];
		[image setTemplate:isTemplate];

		if (appDelegate && appDelegate.statusItem) {
			appDelegate.statusItem.button.image = image;
		}
	});
}

void NeruSetTitle(const char *title) {
	NSString *str = [NSString stringWithUTF8String:title] ?: @"";

	dispatch_async(dispatch_get_main_queue(), ^{
		if (appDelegate && appDelegate.statusItem) {
			appDelegate.statusItem.button.title = str;
		}
	});
}

#pragma mark - Menu Item Lookup

NSMenuItem *findItemByTagInMenu(NSMenu *menu, int menuId) {
	if (!menu)
		return nil;

	NSMenuItem *item = [menu itemWithTag:menuId];
	if (item)
		return item;

	for (NSMenuItem *menuItem in [menu itemArray]) {
		if ([menuItem hasSubmenu]) {
			item = findItemByTagInMenu([menuItem submenu], menuId);
			if (item)
				return item;
		}
	}

	return nil;
}

NSMenuItem *findItemByTag(int menuId) {
	if (!appDelegate || !appDelegate.menu)
		return nil;

	return findItemByTagInMenu(appDelegate.menu, menuId);
}

#pragma mark - Helper Functions

void runOnMainThread(void (^block)(void)) {
	if ([NSThread isMainThread]) {
		block();
	} else {
		dispatch_async(dispatch_get_main_queue(), block);
	}
}

#pragma mark - Menu Item Functions

void NeruAddMenuItem(int menuId, const char *title, short disabled, short checked) {
	NSString *titleStr = [NSString stringWithUTF8String:title] ?: @"";

	runOnMainThread(^{
		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:titleStr action:@selector(itemClicked:) keyEquivalent:@""];
		[item setTarget:appDelegate];
		[item setTag:menuId];
		[item setEnabled:!disabled];
		[item setState:checked ? NSControlStateValueOn : NSControlStateValueOff];

		[appDelegate.menu addItem:item];
	});
}

void NeruAddSubMenuItem(int parentId, int menuId, const char *title, short disabled, short checked) {
	NSString *titleStr = [NSString stringWithUTF8String:title] ?: @"";

	runOnMainThread(^{
		NSMenuItem *parent = findItemByTag(parentId);
		if (!parent)
			return;

		if (![parent submenu]) {
			NSMenu *submenu = [[NSMenu alloc] init];
			[submenu setAutoenablesItems:NO];
			[parent setSubmenu:submenu];
		}

		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:titleStr action:@selector(itemClicked:) keyEquivalent:@""];
		[item setTarget:appDelegate];
		[item setTag:menuId];
		[item setEnabled:!disabled];
		[item setState:checked ? NSControlStateValueOn : NSControlStateValueOff];

		[[parent submenu] addItem:item];
	});
}

void NeruAddSeparator(int parentId) {
	runOnMainThread(^{
		if (parentId == 0) {
			[appDelegate.menu addItem:[NSMenuItem separatorItem]];
			return;
		}

		NSMenuItem *parent = findItemByTag(parentId);
		if (!parent)
			return;

		if (![parent submenu]) {
			NSMenu *submenu = [[NSMenu alloc] init];
			[submenu setAutoenablesItems:NO];
			[parent setSubmenu:submenu];
		}

		[[parent submenu] addItem:[NSMenuItem separatorItem]];
	});
}

void NeruHideMenuItem(int menuId) {
	runOnMainThread(^{
		[findItemByTag(menuId) setHidden:YES];
	});
}

void NeruShowMenuItem(int menuId) {
	runOnMainThread(^{
		[findItemByTag(menuId) setHidden:NO];
	});
}

void NeruSetItemChecked(int menuId, short checked) {
	runOnMainThread(^{
		[findItemByTag(menuId) setState:checked ? NSControlStateValueOn : NSControlStateValueOff];
	});
}

void NeruSetItemDisabled(int menuId, short disabled) {
	runOnMainThread(^{
		[findItemByTag(menuId) setEnabled:!disabled];
	});
}

void NeruSetItemTitle(int menuId, const char *title) {
	NSString *str = [NSString stringWithUTF8String:title] ?: @"";

	runOnMainThread(^{
		[findItemByTag(menuId) setTitle:str];
	});
}

void NeruSetItemShortcut(int menuId, const char *key) {
	NSString *str = [NSString stringWithUTF8String:key] ?: @"";

	runOnMainThread(^{
		[findItemByTag(menuId) setKeyEquivalent:str];
	});
}

#pragma mark - About Panel

static NSRunningApplication *_appBeforeAbout;

/// Return focus to the previous app when the About panel closes. Without this,
/// Neru stays active with no window.
static void restoreFocusAfterAbout(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		[[NSNotificationCenter defaultCenter]
		    addObserverForName:NSWindowWillCloseNotification
		                object:nil
		                 queue:nil
		            usingBlock:^(NSNotification *note) {
			            // No other Neru window has a close button.
			            NSWindow *window = note.object;
			            if ((window.styleMask & NSWindowStyleMaskClosable) && [NSApp isActive]) {
				            [_appBeforeAbout activateWithOptions:0];
			            }
		            }];
	});
}

void NeruShowAbout(const char *version) {
	NSString *str = [NSString stringWithFormat:@"Version %s", version];

	runOnMainThread(^{
		if (![NSApp isActive]) {
			_appBeforeAbout = [NSWorkspace sharedWorkspace].frontmostApplication;
		}
		restoreFocusAfterAbout();

		[NSApp activateIgnoringOtherApps:YES];
		// A binary outside Neru.app has no name or version of its own.
		[NSApp orderFrontStandardAboutPanelWithOptions:@{
			NSAboutPanelOptionApplicationName : @"Neru",
			NSAboutPanelOptionApplicationVersion : str,
			NSAboutPanelOptionVersion : @"",
		}];
	});
}
