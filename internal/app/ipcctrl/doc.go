// Package ipcctrl routes IPC commands to application behavior. Transport lives
// in internal/adapter/ipc. Controller takes a Deps struct so commands run
// without a daemon. A nil dependency makes the commands that need it report
// unavailable.
package ipcctrl
