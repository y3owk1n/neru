//
//  alert.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "accessibility.h"
#import "alert.h"
#import "alert_run.h"
#import "nativelog.h"

#import <Cocoa/Cocoa.h>
#import <CommonCrypto/CommonDigest.h>
#import <UserNotifications/UserNotifications.h>

#pragma mark - Internal Function Declaration

static int showAlertOnMainThread(const char *title, const char *body, const char *configPath);
static int showOnboardingAlertOnMainThread(const char *configPath);
static int showAccessibilityPermissionStartupAlertOnMainThread(void);
static void showStartupFailureAlertOnMainThread(const char *title, const char *body);

/// Startup alerts run before the tray creates NSApp, and without it an alert
/// returns without showing. Call on the main thread.
static void ensureApplication(void) { [NSApplication sharedApplication]; }

#pragma mark - Alert Functions

/// Show a config validation error alert, worded by configalert
/// @param title The alert heading
/// @param body The error, the config path and what Neru does next
/// @param configPath The path Copy Path copies
/// @return 1 if user clicked OK, 2 if user clicked Copy Path, 0 otherwise
int NeruShowConfigValidationErrorAlert(const char *title, const char *body, const char *configPath) {
	@autoreleasepool {
		__block int result = 0;

		// UI work runs on the main thread
		if ([NSThread isMainThread]) {
			result = showAlertOnMainThread(title, body, configPath);
		} else {
			dispatch_sync(dispatch_get_main_queue(), ^{
				result = showAlertOnMainThread(title, body, configPath);
			});
		}

		return result;
	}
}

/// Internal function to show alert on main thread
static int showAlertOnMainThread(const char *title, const char *body, const char *configPath) {
	ensureApplication();

	NSString *path = configPath ? [NSString stringWithUTF8String:configPath] : nil;

	NSAlert *alert = [[NSAlert alloc] init];
	NSString *heading = title ? [NSString stringWithUTF8String:title] : nil;
	NSString *text = body ? [NSString stringWithUTF8String:body] : nil;
	alert.messageText = heading ?: @"";
	alert.informativeText = text ?: @"";
	alert.alertStyle = NSAlertStyleWarning;
	alert.icon = [NSImage imageNamed:NSImageNameCaution];

	[alert addButtonWithTitle:@"OK"];
	[alert addButtonWithTitle:@"Copy Path"];

	// Bring the alert to the front with focus
	[[alert window] setLevel:NSFloatingWindowLevel];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	[[alert window] center];
	[[alert window] makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];

	// Run modal and revert activation policy once dismissed
	NSModalResponse response = NeruRunAlert(alert);
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];

	if (response == NSAlertFirstButtonReturn) {
		return 1;
	} else if (response == NSAlertSecondButtonReturn) {
		NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
		[pasteboard clearContents];
		if (path) {
			[pasteboard setString:path forType:NSPasteboardTypeString];
		}
		return 2;
	}

	return 0;
}

/// Show an alert saying Neru failed to start, before the daemon exits.
/// @param title The alert heading
/// @param body The startup error and where to look next
void NeruShowStartupFailureAlert(const char *title, const char *body) {
	@autoreleasepool {
		if ([NSThread isMainThread]) {
			showStartupFailureAlertOnMainThread(title, body);
		} else {
			dispatch_sync(dispatch_get_main_queue(), ^{
				showStartupFailureAlertOnMainThread(title, body);
			});
		}
	}
}

/// Internal function to show the startup failure alert on main thread.
/// @param title The alert heading
/// @param body The startup error and where to look next
static void showStartupFailureAlertOnMainThread(const char *title, const char *body) {
	ensureApplication();

	NSAlert *alert = [[NSAlert alloc] init];
	NSString *heading = title ? [NSString stringWithUTF8String:title] : nil;
	NSString *text = body ? [NSString stringWithUTF8String:body] : nil;
	alert.messageText = heading ?: @"";
	alert.informativeText = text ?: @"";
	alert.alertStyle = NSAlertStyleWarning;
	alert.icon = [NSImage imageNamed:NSImageNameCaution];

	[alert addButtonWithTitle:@"OK"];

	[[alert window] setLevel:NSFloatingWindowLevel];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	[[alert window] center];
	[[alert window] makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];

	NeruRunAlert(alert);
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
}

/// Show a config onboarding alert for new users
/// @param configPath The default config path that will be created
/// @return 1 if user clicked Create Config, 2 if user clicked Use Defaults, 3 if user clicked Quit
int NeruShowConfigOnboardingAlert(const char *configPath) {
	@autoreleasepool {
		__block int result = 0;

		if ([NSThread isMainThread]) {
			result = showOnboardingAlertOnMainThread(configPath);
		} else {
			dispatch_sync(dispatch_get_main_queue(), ^{
				result = showOnboardingAlertOnMainThread(configPath);
			});
		}

		return result;
	}
}

/// Internal function to show onboarding alert on main thread
/// @param configPath The default config path that will be created
/// @return 1 if user clicked Create Config, 2 if user clicked Use Defaults, 3 if user clicked Quit
static int showOnboardingAlertOnMainThread(const char *configPath) {
	ensureApplication();

	NSString *path = configPath ? [NSString stringWithUTF8String:configPath] : @"~/.config/neru/config.toml";

	NSAlert *alert = [[NSAlert alloc] init];
	alert.messageText = @"👋 Welcome to Neru!";
	alert.informativeText =
	    [NSString stringWithFormat:@"No configuration file found.\n\nA default config will be created at:\n%@\n\nYou "
	                               @"can run 'neru config init' later to recreate it.",
	                               path];
	alert.alertStyle = NSAlertStyleInformational;

	[alert addButtonWithTitle:@"Create Config"];
	[alert addButtonWithTitle:@"Use Defaults (No Config)"];
	[alert addButtonWithTitle:@"Quit"];

	// Bring the alert to the front with focus
	[[alert window] setLevel:NSFloatingWindowLevel];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	[[alert window] center];
	[[alert window] makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];

	// Run modal and revert activation policy once dismissed
	NSModalResponse response = NeruRunAlert(alert);
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];

	if (response == NSAlertFirstButtonReturn) {
		return 1;
	} else if (response == NSAlertSecondButtonReturn) {
		return 2;
	} else if (response == NSAlertThirdButtonReturn) {
		return 3;
	}

	return 0;
}

/// Show the startup accessibility permission guidance alert.
int NeruShowAccessibilityPermissionStartupAlert(void) {
	@autoreleasepool {
		__block int result = 0;

		if ([NSThread isMainThread]) {
			result = showAccessibilityPermissionStartupAlertOnMainThread();
		} else {
			dispatch_sync(dispatch_get_main_queue(), ^{
				result = showAccessibilityPermissionStartupAlertOnMainThread();
			});
		}

		return result;
	}
}

/// Internal function to show the accessibility permission alert on main thread.
static int showAccessibilityPermissionStartupAlertOnMainThread(void) {
	ensureApplication();

	// macOS 27.3 has no prompt, so the user adds Neru to the list by hand.
	static const NSOperatingSystemVersion macOS273 = {27, 3, 0};
	NSString *steps = [[NSProcessInfo processInfo] isOperatingSystemAtLeastVersion:macOS273]
	                      ? @"Click Request Permission to open System Settings. Click +, pick Neru under Recently "
	                        @"Requested, then click Override System Protections, not Choose Apps. Return here and "
	                        @"click Granted, Start Neru."
	                      : @"Click Request Permission to open the macOS permission flow, grant access in System "
	                        @"Settings, then return here and click Granted, Start Neru.";

	while (NeruCheckAccessibilityPermissions() != 1) {
		NSAlert *alert = [[NSAlert alloc] init];
		alert.messageText = @"Accessibility Permission Needed";
		alert.informativeText = [@"Neru needs Accessibility permission to work. " stringByAppendingString:steps];
		alert.alertStyle = NSAlertStyleWarning;
		alert.icon = [NSImage imageNamed:NSImageNameCaution];

		[alert addButtonWithTitle:@"Request Permission"];
		[alert addButtonWithTitle:@"Granted, Start Neru"];
		[alert addButtonWithTitle:@"Quit"];

		[[alert window] setLevel:NSFloatingWindowLevel];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		[[alert window] center];
		[[alert window] makeKeyAndOrderFront:nil];
		[NSApp activateIgnoringOtherApps:YES];

		NSModalResponse response = NeruRunAlert(alert);
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];

		if (response == NSAlertFirstButtonReturn) {
			NeruRequestAccessibilityPermissions();
		} else if (response == NSAlertThirdButtonReturn) {
			return 2;
		}
	}

	return 1;
}

#pragma mark - Notification Delegate

/// Shows notifications while the app is in the foreground, which
/// UNUserNotificationCenter otherwise suppresses.
@interface NeruNotificationDelegate : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation NeruNotificationDelegate

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions))completionHandler {
	completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionSound);
}

@end

#pragma mark - Notification Functions

static void showNotificationWithUNUserNotificationCenter(NSString *title, NSString *message);

/// Serial queue guarding the notification state below. Touch
/// _pendingCompletions, _notificationAuthorized and _notificationSetupDone only
/// on it.
static dispatch_queue_t _notificationSetupQueue;
/// Completions waiting for the first authorization response.
static NSMutableArray<void (^)(BOOL)> *_pendingCompletions;
/// Cached authorization result.
static BOOL _notificationAuthorized = NO;
/// YES once requestAuthorizationWithOptions has resolved.
static BOOL _notificationSetupDone = NO;

/// Sets up the delegate and requests authorization once. Completions queue
/// until the first answer arrives, later ones run right away.
static void ensureNotificationSetup(void (^completion)(BOOL authorized)) {
	// Static because UNUserNotificationCenter.delegate is weak.
	static NeruNotificationDelegate *delegate = nil;
	static dispatch_once_t onceToken;

	dispatch_once(&onceToken, ^{
		@autoreleasepool {
			_notificationSetupQueue = dispatch_queue_create("com.neru.notification.setup", DISPATCH_QUEUE_SERIAL);
			_pendingCompletions = [NSMutableArray array];

			delegate = [[NeruNotificationDelegate alloc] init];

			UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
			center.delegate = delegate;

			[center requestAuthorizationWithOptions:(UNAuthorizationOptionAlert | UNAuthorizationOptionSound |
			                                         UNAuthorizationOptionBadge)
			                      completionHandler:^(BOOL granted, NSError *_Nullable error) {
				                      if (error) {
					                      NeruLog(
					                          NeruLogLevelWarn, @"Notification authorization failed",
					                          error.localizedDescription);
				                      }

				                      if (!granted) {
					                      NeruLog(NeruLogLevelWarn, @"Notification authorization denied", nil);
				                      }

				                      // dispatch_sync is safe. This runs on a system queue and the
				                      // pending blocks don't re-enter _notificationSetupQueue.
				                      dispatch_sync(_notificationSetupQueue, ^{
					                      _notificationAuthorized = granted;
					                      _notificationSetupDone = YES;

					                      for (void (^pending)(BOOL) in _pendingCompletions) {
						                      pending(granted);
					                      }

					                      [_pendingCompletions removeAllObjects];
				                      });
			                      }];
		}
	});

	dispatch_async(_notificationSetupQueue, ^{
		if (_notificationSetupDone) {
			if (completion) {
				completion(_notificationAuthorized);
			}
		} else {
			if (completion) {
				[_pendingCompletions addObject:completion];
			}
		}
	});
}

/// Fire and forget. Returns before the notification is delivered.
void NeruShowNotification(const char *title, const char *message) {
	@autoreleasepool {
		NSString *nsTitle = title ? [NSString stringWithUTF8String:title] : @"Neru";
		NSString *nsMessage = message ? [NSString stringWithUTF8String:message] : @"";

		NSString *bundleId = [[NSBundle mainBundle] bundleIdentifier];

		if (bundleId != nil) {
			showNotificationWithUNUserNotificationCenter(nsTitle, nsMessage);
		} else {
			// No bundle means no notification center, so write to the terminal.
			NSString *line = [NSString stringWithFormat:@"Neru: [%@] %@\n", nsTitle, nsMessage];
			[[NSFileHandle fileHandleWithStandardError] writeData:[line dataUsingEncoding:NSUTF8StringEncoding]];
		}
	}
}

/// Deterministic notification ID from title and message, so repeats replace
/// each other and distinct messages stack. Hashed with SHA-256 so different
/// pairs can't collide on the separator.
static NSString *notificationIdentifierForContent(NSString *title, NSString *message) {
	NSString *combined = [NSString stringWithFormat:@"%@\x1F%@", title, message];
	NSData *data = [combined dataUsingEncoding:NSUTF8StringEncoding];
	unsigned char hash[CC_SHA256_DIGEST_LENGTH];
	CC_SHA256(data.bytes, (CC_LONG)data.length, hash);
	NSMutableString *hex = [NSMutableString stringWithCapacity:CC_SHA256_DIGEST_LENGTH * 2];
	for (int i = 0; i < CC_SHA256_DIGEST_LENGTH; i++) {
		[hex appendFormat:@"%02x", hash[i]];
	}
	return [NSString stringWithFormat:@"neru.notification.%@", hex];
}

static void showNotificationWithUNUserNotificationCenter(NSString *title, NSString *message) {
	ensureNotificationSetup(^(BOOL authorized) {
		if (!authorized) {
			return;
		}
		UNMutableNotificationContent *content = [[UNMutableNotificationContent alloc] init];
		content.title = title;
		content.body = message;
		content.sound = [UNNotificationSound defaultSound];
		// Same title and message (e.g. secure input warnings) replace each other.
		NSString *identifier = notificationIdentifierForContent(title, message);
		UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:identifier
		                                                                      content:content
		                                                                      trigger:nil];
		[[UNUserNotificationCenter currentNotificationCenter]
		    addNotificationRequest:request
		     withCompletionHandler:^(NSError *_Nullable addError) {
			     if (addError) {
				     NeruLog(NeruLogLevelWarn, @"Failed to add notification request", addError.localizedDescription);
			     }
		     }];
	});
}
