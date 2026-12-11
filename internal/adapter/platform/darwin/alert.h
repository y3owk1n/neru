//
//  alert.h
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#ifndef ALERT_H
#define ALERT_H

#import <Foundation/Foundation.h>

#pragma mark - Alert Functions

/// Show a config validation error alert, worded by configalert
/// @param title The alert heading
/// @param body The error, the config path and what Neru does next
/// @param configPath The path Copy Path copies
/// @return 1 if user clicked OK, 2 if user clicked Copy Path, 0 otherwise
int NeruShowConfigValidationErrorAlert(const char *title, const char *body, const char *configPath);

/// Show an alert saying Neru failed to start, before the daemon exits, worded
/// by configalert
/// @param title The alert heading
/// @param body The startup error and where to look next
void NeruShowStartupFailureAlert(const char *title, const char *body);

/// Show a config onboarding alert for new users
/// @param configPath The default config path that will be created
/// @return 1 if user clicked Create Config, 2 if user clicked Use Defaults, 3 if user clicked Quit
int NeruShowConfigOnboardingAlert(const char *configPath);

/// Show the startup accessibility permission guidance alert.
/// The alert lets the user request permission and then dismiss it with Done.
/// @return 1 if permission is granted, 2 if the user chose Quit.
int NeruShowAccessibilityPermissionStartupAlert(void);

/// Show a macOS notification. Uses UNUserNotificationCenter in an app bundle,
/// writes to stderr otherwise.
/// @note Asynchronous. Returns before the notification is shown.
/// @param title The notification title
/// @param message The notification message
void NeruShowNotification(const char *title, const char *message);

#endif /* ALERT_H */
