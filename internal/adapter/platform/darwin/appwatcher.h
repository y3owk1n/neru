//
//  appwatcher.h
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#ifndef APPWATCHER_H
#define APPWATCHER_H

#import <Foundation/Foundation.h>

#pragma mark - App Watcher Functions

/// Start the application watcher
void NeruStartAppWatcher(void);

/// Stop the application watcher
void NeruStopAppWatcher(void);

#pragma mark - UI Change Sources

/// Start reporting front app switches and menu tracking. Both are
/// system-wide, so they run only while hints auto-refresh is watching.
/// Returns at once, work runs on the main queue. No-op if already running.
void NeruStartUIChangeSources(void);

/// Stop the UI change sources. Returns at once. No-op if already off.
void NeruStopUIChangeSources(void);

/// Number of UI change sources installed (0 to 2), after earlier queued starts
/// and stops. For tests.
int NeruUIChangeSourcesInstalled(void);

#endif /* APPWATCHER_H */