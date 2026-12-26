//
//  permission_reset.h
//  Neru
//
//  Copyright © 2026 Neru. All rights reserved.
//

#ifndef PERMISSION_RESET_H
#define PERMISSION_RESET_H

#import <Foundation/Foundation.h>

/// Clears the decision macOS holds for Neru under service, so the next request
/// asks again. Does nothing for a binary outside an app.
/// @param service tccutil service name, such as Accessibility
void NeruResetPermissionDecision(NSString *service);

#endif /* PERMISSION_RESET_H */
