//go:build !linux

package platform

// linuxProfileForCurrentBackend is a stub so ProfileFor(Linux) compiles off
// Linux. Never called there.
func linuxProfileForCurrentBackend() Profile {
	return linuxProfile(DisplayServerUnknown)
}
