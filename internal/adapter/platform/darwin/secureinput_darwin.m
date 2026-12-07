//
//  secureinput.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "alert.h"
#import "secureinput.h"

#import <Carbon/Carbon.h>
#import <Cocoa/Cocoa.h>

#pragma mark - Secure Input Detection

/// Whether secure input is on.
/// @return 1 if secure input is enabled, 0 otherwise
int NeruIsSecureInputEnabled(void) {
	// True when any app turned it on, usually for a focused password field.
	return IsSecureEventInputEnabled() ? 1 : 0;
}

#pragma mark - Secure Input Notification

/// Tell the user secure input is active, through NeruShowNotification in
/// alert.m.
void NeruShowSecureInputNotification(void) {
	NeruShowNotification(
	    "Neru: Secure Input Detected", "Mode activation blocked. A password field or secure input is active.");
}
