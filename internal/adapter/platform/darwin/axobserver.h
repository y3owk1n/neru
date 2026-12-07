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

// Watch the focused app, replacing the previous watch. Registers the
// notification set from axobserver_darwin.m. No-op for the pid already
// watched. Keeps the current watch if the focused app can't be resolved or is
// Neru.
//
// Returns at once. Work runs in order on a serial queue, since AX calls can
// hang and the caller may hold a lock key handling needs.
//
// messagingTimeout (seconds, ignored when <= 0) bounds AX calls to this app
// only, so a wedged app can't hang the observer thread.
void NeruObserverWatchFocusedAsync(float messagingTimeout);

// Stop watching and stop the run-loop thread. Returns at once and runs on the
// control queue, so a notification in flight can still arrive.
void NeruObserverUnwatchAsync(void);

// Watch pid and wait. Returns non-zero on success. On failure nothing is
// watched and the thread stops, so a retry starts clean.
int NeruObserverWatch(int pid, float messagingTimeout);

// Stop watching and wait. Safe when nothing is watched.
void NeruObserverUnwatch(void);

#pragma mark - Test hooks

// Report whether the observer run-loop thread is running.
int NeruObserverThreadRunning(void);

// Created minus released AXObserver refs. Non-zero at idle is a leak.
long NeruObserverLiveObserverCount(void);

// Created minus released app AXUIElement refs. Non-zero at idle is a leak.
long NeruObserverLiveAppElementCount(void);

#endif /* AXOBSERVER_H */
