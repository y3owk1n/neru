#ifndef SYSTRAY_H
#define SYSTRAY_H

#include <stdbool.h>

void NeruNativeLoop(void);
void NeruNativeLoopHeadless(void);
void NeruQuit(void);

/// Dismiss an open modal alert, from any thread. The main queue does not run
/// while an alert is up, so this runs on the main run loop in the alert's mode.
void NeruAbortModal(void);

void NeruSetIcon(const char *iconBytes, int length, bool isTemplate);
void NeruSetTitle(const char *title);

void NeruAddMenuItem(int menuId, const char *title, short disabled, short checked);
void NeruAddSubMenuItem(int parentId, int menuId, const char *title, short disabled, short checked);
void NeruAddSeparator(int parentId);
void NeruHideMenuItem(int menuId);
void NeruShowMenuItem(int menuId);
void NeruSetItemChecked(int menuId, short checked);
void NeruSetItemDisabled(int menuId, short disabled);
void NeruSetItemTitle(int menuId, const char *title);

#endif
