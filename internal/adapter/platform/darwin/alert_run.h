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

#endif /* ALERT_RUN_H */
