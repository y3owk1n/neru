//
//  alert_run.h
//  Neru
//
//  Copyright © 2026 Neru. All rights reserved.
//

#ifndef ALERT_RUN_H
#define ALERT_RUN_H

#import <Cocoa/Cocoa.h>

/// Run alert modally, or report NSModalResponseAbort without showing it once
/// quitting has refused alerts. Every modal alert Neru shows goes through here,
/// so quitting can dismiss one that is up and refuse one still queued.
/// Main thread only.
NSModalResponse NeruRunAlert(NSAlert *alert);

/// Dismiss an open modal alert and refuse every later one, from any thread.
/// The main queue does not run while an alert is up, so the dismissal runs on
/// the main run loop in the alert's mode. Quitting calls it.
void NeruRefuseAlerts(void);

#endif /* ALERT_RUN_H */
