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

/// Start reporting front-application switches and menu tracking sessions. Both
/// fire system-wide, so they run only while hints auto-refresh watches the UI.
/// It returns at once and does the work on the main queue. When the sources
/// already run, it does nothing.
void NeruStartUIChangeSources(void);

/// Stop reporting front-application switches and menu tracking sessions. It
/// returns at once like NeruStartUIChangeSources, and does nothing when the
/// sources are off.
void NeruStopUIChangeSources(void);

/// Report how many of the two sources, the front-switch handler and the menu
/// tracking observer, are installed, after every start and stop queued before
/// the call. For tests.
int NeruUIChangeSourcesInstalled(void);

#endif /* APPWATCHER_H */