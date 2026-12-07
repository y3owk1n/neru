//
//  alert_run.h
//  Neru
//
//  Copyright © 2026 Neru. All rights reserved.
//

#ifndef ALERT_RUN_H
#define ALERT_RUN_H

#import <Cocoa/Cocoa.h>

/// Run alert modally, or return NSModalResponseAbort without showing it once
/// quitting has started. Every modal alert goes through here so quitting can
/// dismiss or refuse it. Main thread only.
NSModalResponse NeruRunAlert(NSAlert *alert);

/// Dismiss an open modal alert and refuse later ones. Any thread. Runs on the
/// main run loop in the modal mode, since the main queue is blocked during an
/// alert.
void NeruRefuseAlerts(void);

#endif /* ALERT_RUN_H */
