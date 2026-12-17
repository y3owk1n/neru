//
//  accessibility_permissions.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "accessibility.h"
#import "nativelog.h"

#import <Cocoa/Cocoa.h>

#pragma mark - Permission Functions

static void resetAccessibilityPermissionDecision(void) {
	NSString *bundleID = [[NSBundle mainBundle] bundleIdentifier];
	if (bundleID == nil || [bundleID length] == 0) {
		bundleID = @"com.y3owk1n.neru";
	}

	NSTask *task = [[NSTask alloc] init];
	task.launchPath = @"/usr/bin/tccutil";
	task.arguments = @[ @"reset", @"Accessibility", bundleID ];

	@try {
		[task launch];
		[task waitUntilExit];

		int status = [task terminationStatus];
		if (status != 0) {
			NeruLog(
			    NeruLogLevelWarn, @"tccutil reset of Accessibility failed, the permission dialog may not appear",
			    [NSString stringWithFormat:@"exit status %d", status]);
		}
	} @catch (NSException *exception) {
		NeruLog(NeruLogLevelWarn, @"Failed to reset the Accessibility permission decision", exception.reason);
	}
}

/// Check if accessibility permissions are granted
/// @return 1 if permissions are granted, 0 otherwise
int NeruCheckAccessibilityPermissions(void) {
	@autoreleasepool {
		Boolean trusted = AXIsProcessTrusted();
		return trusted ? 1 : 0;
	}
}

/// Opens the pane that lists apps allowed to control the Mac. macOS 27.3
/// calls it System & App Protection Override.
static void openAccessibilitySettings(void) {
	NSURL *url = [NSURL URLWithString:@"x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"];
	if (url == nil || ![[NSWorkspace sharedWorkspace] openURL:url])
		NeruLog(NeruLogLevelWarn, @"Failed to open the Accessibility settings pane", nil);
}

/// Request accessibility permissions from macOS
/// @return 1 if permissions are granted after the request, 0 otherwise
int NeruRequestAccessibilityPermissions(void) {
	@autoreleasepool {
		// "Not trusted" can be momentary (seen at login). Recheck so a working
		// grant is never reset.
		if (AXIsProcessTrusted()) {
			NeruLog(NeruLogLevelDebug, @"Accessibility already granted, skipping the permission reset", nil);
			return 1;
		}

		resetAccessibilityPermissionDecision();

		// macOS 27.3 shows no dialog. The request still lists Neru under
		// Recently Requested, so open the pane where the user adds it.
		NSDictionary *options = @{(__bridge id)kAXTrustedCheckOptionPrompt : @YES};
		Boolean trusted = AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)options);

		static const NSOperatingSystemVersion macOS273 = {27, 3, 0};
		if (!trusted && [[NSProcessInfo processInfo] isOperatingSystemAtLeastVersion:macOS273])
			openAccessibilitySettings();

		return trusted ? 1 : 0;
	}
}

#pragma mark - Application Functions

/// Set application attribute
/// @param pid Process identifier
/// @param attribute Attribute name
/// @param value Attribute value
/// @return 1 on success, 0 on failure
int NeruSetApplicationAttribute(int pid, const char *attribute, int value) {
	if (!attribute)
		return 0;

	@autoreleasepool {
		AXUIElementRef appRef = AXUIElementCreateApplication(pid);
		if (!appRef)
			return 0;

		CFStringRef attrName = CFStringCreateWithCString(NULL, attribute, kCFStringEncodingUTF8);
		if (!attrName) {
			CFRelease(appRef);
			return 0;
		}

		// Check if attribute is settable before attempting to set it
		Boolean isSettable = false;
		AXError checkError = AXUIElementIsAttributeSettable(appRef, attrName, &isSettable);
		if (checkError != kAXErrorSuccess || !isSettable) {
			CFRelease(attrName);
			CFRelease(appRef);
			return 0;
		}

		CFBooleanRef boolValue = value ? kCFBooleanTrue : kCFBooleanFalse;
		AXError error = AXUIElementSetAttributeValue(appRef, attrName, boolValue);

		CFRelease(attrName);
		CFRelease(appRef);
		return (error == kAXErrorSuccess) ? 1 : 0;
	}
}
