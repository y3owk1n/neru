//
//  alert_run_darwin.m
//  Neru
//
//  Copyright © 2026 Neru. All rights reserved.
//

#import "alert_run.h"

#import <stdatomic.h>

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
