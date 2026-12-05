//
//  axobserver.h
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//
//  Push-based accessibility change notifications for a single watched
//  application. A dedicated CFRunLoop thread services the observer's
//  callbacks. This layer owns the observer, the application element, and the
//  thread lifecycle. Watch, unwatch, and every AX create/register/release are
//  marshalled onto the run-loop thread, so they are serialized against the
//  observer's own callbacks (the run loop services one thing at a time). This
//  makes it safe to release an AXObserver, since a callback for it can never
//  be running concurrently. The background entry points queue that work
//  and return, so a synchronous AX call that hangs blocks the observer, never a
//  caller's lock.
//

#ifndef AXOBSERVER_H
#define AXOBSERVER_H

#pragma mark - Watch / unwatch

// Watch the application that has focus now. It starts the run-loop thread if
// needed, creates an AXObserver for its pid, registers the fixed notification
// set (defined in axobserver_darwin.m) on the application element, and makes it
// the watched process, tearing down whatever was watched before. Watching the
// pid already watched is a no-op. When the focused application cannot be
// resolved, or is this process, the current watch stays.
//
// It returns at once. The work runs on a serial control queue, after any watch
// or unwatch queued before it, because every step makes an accessibility call
// to the watched application and a caller may hold a lock that key handling
// waits on.
//
// messagingTimeout (seconds, ignored when <= 0) bounds the synchronous AX calls
// this observer makes to the target app, so a wedged app cannot hang the
// observer thread indefinitely. It is set on this app's element only, never
// process-wide, so unrelated accessibility work keeps the default timeout.
void NeruObserverWatchFocusedAsync(float messagingTimeout);

// Stop watching. It tears down the watched observer, if any, and stops the
// run-loop thread. It returns at once and runs on the control queue like a
// watch, so a notification already on its way can still arrive after it
// returns.
void NeruObserverUnwatchAsync(void);

// Watch pid as NeruObserverWatchFocusedAsync does, and wait for the result.
// Returns non-zero on success. On failure nothing is watched afterward and the
// thread is stopped, so a later watch retries from a clean state.
int NeruObserverWatch(int pid, float messagingTimeout);

// Stop watching as NeruObserverUnwatchAsync does, and wait for it. Safe to call
// when nothing is watched.
void NeruObserverUnwatch(void);

#pragma mark - Test hooks

// Report whether the observer run-loop thread is running.
int NeruObserverThreadRunning(void);

// Live count of created-minus-released AXObserver refs. It is zero at idle,
// and a non-zero idle value is a leak.
long NeruObserverLiveObserverCount(void);

// Live count of created-minus-released application AXUIElement refs. It is
// zero at idle, and a non-zero idle value is a leak.
long NeruObserverLiveAppElementCount(void);

#endif /* AXOBSERVER_H */
