//
//  permission_reset_darwin.m
//  Neru
//
//  Copyright © 2026 Neru. All rights reserved.
//

#import "nativelog.h"
#import "permission_reset.h"

/// Bundle ID of the app this binary sits in, or nil outside an app. The main
/// bundle has no ID when Neru runs through a symlink such as Homebrew's, so
/// follow the link first.
static NSString *appBundleID(void) {
	NSString *binary = NSBundle.mainBundle.executablePath.stringByResolvingSymlinksInPath;
	NSString *contents = binary.stringByDeletingLastPathComponent.stringByDeletingLastPathComponent;

	return [NSBundle bundleWithPath:contents.stringByDeletingLastPathComponent].bundleIdentifier;
}

void NeruResetPermissionDecision(NSString *service) {
	// tccutil finds an entry only by bundle ID. Resetting Neru.app's from a
	// plain binary would take the permission from an installed copy.
	NSString *bundleID = appBundleID();
	if (!bundleID) {
		NeruLog(NeruLogLevelWarn, @"Permission not reset, this binary is not in an app", service);
		return;
	}

	NSTask *task = [[NSTask alloc] init];
	task.launchPath = @"/usr/bin/tccutil";
	task.arguments = @[ @"reset", service, bundleID ];

	@try {
		[task launch];
		[task waitUntilExit];

		int status = [task terminationStatus];
		if (status != 0) {
			NeruLog(
			    NeruLogLevelWarn, @"tccutil reset failed, the permission dialog may not appear",
			    [NSString stringWithFormat:@"%@, exit status %d", service, status]);
		}
	} @catch (NSException *exception) {
		NeruLog(
		    NeruLogLevelWarn, @"Failed to reset the permission decision",
		    [NSString stringWithFormat:@"%@, %@", service, exception.reason]);
	}
}
