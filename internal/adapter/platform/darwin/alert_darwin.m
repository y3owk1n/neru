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
#import <stdatomic.h>

#pragma mark - Internal Function Declaration

static int showAlertOnMainThread(const char *errorMessage, const char *configPath);
static int showOnboardingAlertOnMainThread(const char *configPath);
static int showAccessibilityPermissionStartupAlertOnMainThread(void);
static void showStartupFailureAlertOnMainThread(const char *errorMessage);

/// The startup alerts run before the tray creates the application, and without
/// one an alert returns at once without showing. Call on the main thread.
static void ensureApplication(void) { [NSApplication sharedApplication]; }

#pragma mark - Alert Functions

/// Show a config validation error alert with error details and config path
/// @param errorMessage The error message to display
/// @param configPath The path to the config file
/// @return 1 if user clicked OK, 2 if user clicked Copy Path, 0 otherwise
int NeruShowConfigValidationErrorAlert(const char *errorMessage, const char *configPath) {
	@autoreleasepool {
		__block int result = 0;

		// Ensure we're on the main thread for UI operations
		if ([NSThread isMainThread]) {
			result = showAlertOnMainThread(errorMessage, configPath);
		} else {
			dispatch_sync(dispatch_get_main_queue(), ^{
				result = showAlertOnMainThread(errorMessage, configPath);
			});
		}

		return result;
	}
}

/// Internal function to show alert on main thread
/// @param errorMessage The error message to display
/// @param configPath The path to the config file
/// @return 1 if user clicked OK, 2 if user clicked Copy Path, 0 otherwise
static int showAlertOnMainThread(const char *errorMessage, const char *configPath) {
	ensureApplication();

	NSString *error = errorMessage ? [NSString stringWithUTF8String:errorMessage] : @"Unknown error";
	NSString *path = configPath ? [NSString stringWithUTF8String:configPath] : @"No config file";

	NSAlert *alert = [[NSAlert alloc] init];
	alert.messageText = @"⚠️ Configuration Validation Failed";
	alert.informativeText =
	    [NSString stringWithFormat:@"Neru encountered an error while loading your configuration file:\n\n%@\n\nConfig "
	                               @"file: %@",
	                               error, path];
	alert.alertStyle = NSAlertStyleWarning;
	alert.icon = [NSImage imageNamed:NSImageNameCaution];

	[alert addButtonWithTitle:@"OK"];
	[alert addButtonWithTitle:@"Copy Path"];

	// Bring alert to front and ensure it receives focus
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
/// @param errorMessage The startup error to display
void NeruShowStartupFailureAlert(const char *errorMessage) {
	@autoreleasepool {
		if ([NSThread isMainThread]) {
			showStartupFailureAlertOnMainThread(errorMessage);
		} else {
			dispatch_sync(dispatch_get_main_queue(), ^{
				showStartupFailureAlertOnMainThread(errorMessage);
			});
		}
	}
}

/// Internal function to show the startup failure alert on main thread.
/// @param errorMessage The startup error to display
static void showStartupFailureAlertOnMainThread(const char *errorMessage) {
	ensureApplication();

	NSString *error = errorMessage ? [NSString stringWithUTF8String:errorMessage] : @"Unknown error";

	NSAlert *alert = [[NSAlert alloc] init];
	alert.messageText = @"Neru Could Not Start";
	alert.informativeText = [NSString
	    stringWithFormat:@"%@\n\nThe log has the details. Run neru doctor in a terminal to check the setup.", error];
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

	// Bring alert to front and ensure it receives focus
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

	while (NeruCheckAccessibilityPermissions() != 1) {
		NSAlert *alert = [[NSAlert alloc] init];
		alert.messageText = @"Accessibility Permission Needed";
		alert.informativeText =
		    @"Neru needs Accessibility permission to work. Click Request Permission to open the macOS permission "
		    @"flow, grant access in System Settings, then return here and click Granted, Start Neru.";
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

#pragma mark - Refusing Alerts

// Set once quitting has begun. Read on the main thread, written from any thread.
static atomic_bool gAlertsRefused = false;

NSModalResponse NeruRunAlert(NSAlert *alert) {
	if (atomic_load(&gAlertsRefused)) {
		[[alert window] orderOut:nil];
		return NSModalResponseAbort;
	}

	return [alert runModal];
}

void NeruRefuseAlerts(void) {
	atomic_store(&gAlertsRefused, true);

	CFRunLoopRef mainLoop = CFRunLoopGetMain();
	CFRunLoopPerformBlock(mainLoop, (__bridge CFArrayRef) @[ NSModalPanelRunLoopMode, NSDefaultRunLoopMode ], ^{
		if (![NSApp modalWindow])
			return;

		[NSApp abortModal];

		// The modal loop acts on the abort after its next event.
		NSEvent *event = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
		                                    location:NSZeroPoint
		                               modifierFlags:0
		                                   timestamp:0
		                                windowNumber:0
		                                     context:nil
		                                     subtype:0
		                                       data1:0
		                                       data2:0];
		if (event)
			[NSApp postEvent:event atStart:YES];
	});
	CFRunLoopWakeUp(mainLoop);
}

#pragma mark - Notification Delegate

/// Delegate that allows notifications to be displayed even when the app is in the foreground.
/// Without this, UNUserNotificationCenter silently suppresses foreground notifications.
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

/// Guards all mutable notification state below. Every read/write of
/// _pendingCompletions, _notificationAuthorized, and _notificationSetupDone
/// MUST happen on this serial queue. Do NOT access them from any other context.
static dispatch_queue_t _notificationSetupQueue;
/// Completions queued before the first authorization response is known.
/// Protected by _notificationSetupQueue.
static NSMutableArray<void (^)(BOOL)> *_pendingCompletions;
/// Cached authorization result. Protected by _notificationSetupQueue.
static BOOL _notificationAuthorized = NO;
/// Set to YES once requestAuthorizationWithOptions has resolved.
/// Protected by _notificationSetupQueue.
static BOOL _notificationSetupDone = NO;

/// Lazily initializes the notification delegate and requests authorization once.
/// Completions arriving before the first authorization response are queued and
/// drained once the result is known. Subsequent calls dispatch immediately.
static void ensureNotificationSetup(void (^completion)(BOOL authorized)) {
	// Static to ensure the delegate lives for the program's lifetime.
	// UNUserNotificationCenter.delegate is weak and would silently nil out otherwise.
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

				                      // Safe to dispatch_sync here. This completion handler runs on a
				                      // system queue (not _notificationSetupQueue), so no deadlock.
				                      // The pending blocks only call addNotificationRequest (async)
				                      // and do not re-enter _notificationSetupQueue.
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

/// Fire-and-forget: the UNUserNotificationCenter path is fully asynchronous.
/// This function returns before the notification is actually delivered.
void NeruShowNotification(const char *title, const char *message) {
	@autoreleasepool {
		NSString *nsTitle = title ? [NSString stringWithUTF8String:title] : @"Neru";
		NSString *nsMessage = message ? [NSString stringWithUTF8String:message] : @"";

		NSString *bundleId = [[NSBundle mainBundle] bundleIdentifier];

		if (bundleId != nil) {
			showNotificationWithUNUserNotificationCenter(nsTitle, nsMessage);
		} else {
			// Without a bundle there is no notification center, so the
			// notification goes to the terminal Neru was launched from.
			NSString *line = [NSString stringWithFormat:@"Neru: [%@] %@\n", nsTitle, nsMessage];
			[[NSFileHandle fileHandleWithStandardError] writeData:[line dataUsingEncoding:NSUTF8StringEncoding]];
		}
	}
}

/// Generates a deterministic identifier for notification coalescing.
/// Notifications with the same title AND message will replace each other instead
/// of stacking, while distinct messages (even under the same title) are shown separately.
/// Uses a SHA-256 hash to avoid ambiguous separator collisions between different
/// title/message pairs (e.g. title="a.b" + message="c" vs title="a" + message="b.c").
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
		// Use a deterministic identifier so repeated notifications with the same
		// title and message (e.g. secure input warnings) replace each other instead of stacking.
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
