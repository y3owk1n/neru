//
//  theme.h
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#ifndef THEME_H
#define THEME_H

#import <Foundation/Foundation.h>

#pragma mark - Theme Detection Functions

/// Whether macOS Dark Mode is on.
/// @return 1 if Dark Mode is active, 0 if Light Mode
int NeruIsDarkMode(void);

/// Call the Go callback handleThemeChanged when the system appearance
/// changes.
void NeruStartThemeObserver(void);

/// Stop observing theme changes.
void NeruStopThemeObserver(void);

#endif /* THEME_H */
