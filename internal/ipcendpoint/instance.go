package ipcendpoint

import "github.com/y3owk1n/neru/internal/derrors"

// ErrAlreadyRunning is what AcquireInstanceLock returns when another daemon
// for this user holds the lock.
var ErrAlreadyRunning = derrors.New(derrors.CodeIPCFailed, "neru is already running")
