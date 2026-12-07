//
//  secureinput.h
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#ifndef SECUREINPUT_H
#define SECUREINPUT_H

#import <Foundation/Foundation.h>

#pragma mark - Secure Input Detection

/// Whether macOS secure input is on.
/// @return 1 if secure input is enabled, 0 otherwise
int NeruIsSecureInputEnabled(void);

/// Tell the user secure input is active.
void NeruShowSecureInputNotification(void);

#endif /* SECUREINPUT_H */
