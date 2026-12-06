// Health and capability reporting for neru doctor: the health handler
// plus the capability/profile serialization helpers it uses.

package ipcctrl

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/adapter/platform"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/state"
	"github.com/y3owk1n/neru/internal/ports"
)

func (h *InfoHandler) handleHealth(ctx context.Context, _ ipc.Command) ipc.Response {
	hasErrors := false
	// --- component checks ---------------------------------------------------
	components := make(map[string]string)
	capabilities := capabilitiesMap(h.systemCapabilities())
	// The event tap is only enabled during active modes (hints/grid/scroll),
	// so "disabled" in idle mode is expected and healthy.
	if h.eventTap != nil {
		status, ok := eventTapStatus(h.eventTap)
		components["event_tap"] = status
		hasErrors = hasErrors || !ok
	} else {
		components["event_tap"] = healthNotInitialized
		hasErrors = true
	}
	// IPC server (implicitly healthy since we're responding, but verify)
	if h.ipcServer != nil {
		if h.ipcServer.IsRunning() {
			components["ipc_server"] = "ok"
		} else {
			components["ipc_server"] = "not running"
			hasErrors = true
		}
	} else {
		components["ipc_server"] = healthNotInitialized
		hasErrors = true
	}

	if h.appState != nil {
		status, ok := hotkeysStatus(h.appState, h.hotkeys)
		components["hotkeys"] = status
		hasErrors = hasErrors || !ok
	}

	cfg := h.configSnapshot()
	if cfg != nil {
		validateErr := cfg.Validate()
		if validateErr != nil {
			components["config"] = validateErr.Error()
			hasErrors = true
		} else {
			components["config"] = "ok"
		}
	} else {
		components["config"] = "not loaded"
		hasErrors = true
	}

	if reporter, ok := h.eventTap.(ports.KeyboardLayoutReporter); ok {
		var requested string
		if cfg != nil {
			requested = strings.TrimSpace(cfg.General.KBLayoutToUse.ForOS(runtime.GOOS))
		}

		status, found := keyboardLayoutsStatus(reporter.KeyboardLayouts(), requested)
		components["keyboard_layouts"] = status
		hasErrors = hasErrors || !found
	}

	for key, value := range capabilities {
		// Skip informational sibling fields (e.g. dark_mode_detection_detail).
		// See detailSuffix for the contract.
		if strings.HasSuffix(key, detailSuffix) {
			continue
		}

		status, _ := value.(string)

		components["capability."+key] = status
		if key != "platform" && !capabilityStatusSupported(status) {
			hasErrors = true
		}
	}
	// Service health checks (accessibility + overlay per service)
	serviceChecks := map[string]map[string]error{}
	if h.hintService != nil {
		serviceChecks["hints"] = h.hintService.Health(ctx)
	} else {
		components["hints"] = healthNotInitialized
		hasErrors = true
	}

	if h.gridService != nil {
		serviceChecks["grid"] = h.gridService.Health(ctx)
	} else {
		components["grid"] = healthNotInitialized
		hasErrors = true
	}

	if h.actionService != nil {
		serviceChecks["action"] = h.actionService.Health(ctx)
	} else {
		components["action"] = healthNotInitialized
		hasErrors = true
	}

	if h.scrollService != nil {
		serviceChecks["scroll"] = h.scrollService.Health(ctx)
	} else {
		components["scroll"] = healthNotInitialized
		hasErrors = true
	}
	// Flatten service sub-checks into components map
	for service, checks := range serviceChecks {
		for check, err := range checks {
			key := service + "." + check

			if err != nil {
				components[key] = err.Error()
				hasErrors = true

				h.logger.Debug("Health check failed",
					zap.String("service", service),
					zap.String("check", check),
					zap.Error(err))
			} else {
				components[key] = "ok"
			}
		}
	}

	// --- metadata -----------------------------------------------------------
	configPath := h.ResolveConfigPath()

	mode := ""
	if h.appState != nil {
		mode = h.appState.ModeName()
	}

	data := map[string]any{
		"version":      ipc.BuildVersion(),
		"config":       configPath,
		"mode":         mode,
		"capabilities": capabilities,
		"profile":      profileMap(platform.CurrentProfile()),
		"components":   components,
	}

	response := ipc.Response{
		Success: !hasErrors,
		Data:    data,
		Code:    ipc.CodeOK,
	}

	if hasErrors {
		response.Code = ipc.CodeActionFailed
	}

	return response
}

// systemCapabilities is the platform preset with the overlay row replaced by
// what the overlay reports about itself. The preset can only name what was
// built. The manager knows what came up, which on Windows decides whether
// hints draw through Direct2D or the GDI fallback.
func (h *InfoHandler) systemCapabilities() ports.PlatformCapabilities {
	if h.systemPort == nil {
		return ports.PlatformCapabilities{}
	}

	capabilities := h.systemPort.Capabilities()

	if reporter, ok := h.overlay.(ports.OverlayCapabilityReporter); ok {
		capabilities.Overlay = reporter.OverlayCapabilities()
	}

	return capabilities
}

func capabilitiesMap(capabilities ports.PlatformCapabilities) map[string]any {
	if capabilities.Platform == "" {
		return map[string]any{}
	}

	out := map[string]any{"platform": capabilities.Platform}

	for _, entry := range capabilities.Entries() {
		out[string(entry.Key)] = capabilityString(entry.FeatureCapability)
	}

	// Surface dark-mode Detail as a sibling field so `neru doctor` can render
	// the current live state (e.g. "current state: dark (source=xdg-portal)")
	// without having to expand FeatureCapability into its own structured map.
	// Only Linux probes a live state into Detail. Darwin/Windows leave a static
	// description there, so gate on platform to keep it out of their output.
	if detail := capabilities.DarkModeDetection.Detail; detail != "" &&
		strings.HasPrefix(capabilities.Platform, "linux") {
		out[string(ports.CapabilityDarkModeDetection)+detailSuffix] = detail
	}

	// The overlay detail is live wherever the overlay port reports it (see
	// systemCapabilities), so it is surfaced whenever there is one.
	if detail := capabilities.Overlay.Detail; detail != "" {
		out[string(ports.CapabilityOverlay)+detailSuffix] = detail
	}

	// Notifications get the same treatment, gated on the status rather than on
	// the platform, because "stub" alone does not tell a user whether a daemon to
	// install, a build to change, or nothing at all would fix it, while the
	// supported detail only restates the mechanism and is left out. Linux
	// probes a live reason into this. The other platforms carry a static one,
	// and either is worth the line when the capability is not there.
	if detail := capabilities.Notifications.Detail; detail != "" &&
		!capabilities.Notifications.Supported() {
		out[string(ports.CapabilityNotifications)+detailSuffix] = detail
	}

	// Scroll gets the notification treatment. A Linux downgrade names the
	// device the user has to make writable, which is the whole fix.
	if detail := capabilities.Scroll.Detail; detail != "" &&
		!capabilities.Scroll.Supported() {
		out[string(ports.CapabilityScroll)+detailSuffix] = detail
	}

	if detail := capabilities.MouseButtons.Detail; detail != "" &&
		!capabilities.MouseButtons.Supported() {
		out[string(ports.CapabilityMouseButtons)+detailSuffix] = detail
	}

	// Focused-app inspection is the third, gated the same way, because the one
	// thing a bare "stub" cannot say is that nothing is wrong. Linux probes it
	// live, so a desktop with no window focused reports the same status as a
	// session with no window manager, and only the detail separates "focus
	// something" from "install something".
	if detail := capabilities.Process.Detail; detail != "" &&
		!capabilities.Process.Supported() {
		out[string(ports.CapabilityProcess)+detailSuffix] = detail
	}

	return out
}

func profileMap(profile platform.Profile) map[string]any {
	return map[string]any{
		"os":                          string(profile.OS),
		"primary_modifier":            action.PrimaryModifier().Canonical(),
		"display_server":              string(profile.DisplayServer),
		"accessibility_backend":       profile.Accessibility.Name,
		"accessibility_build_mode":    string(profile.Accessibility.BuildMode),
		"accessibility_notes":         profile.Accessibility.Notes,
		"hotkeys_backend":             profile.Hotkeys.Name,
		"hotkeys_build_mode":          string(profile.Hotkeys.BuildMode),
		"hotkeys_notes":               profile.Hotkeys.Notes,
		"keyboard_capture_backend":    profile.KeyboardCapture.Name,
		"keyboard_capture_build_mode": string(profile.KeyboardCapture.BuildMode),
		"keyboard_capture_notes":      profile.KeyboardCapture.Notes,
		"overlay_backend":             profile.Overlay.Name,
		"overlay_build_mode":          string(profile.Overlay.BuildMode),
		"overlay_notes":               profile.Overlay.Notes,
		"notifications_backend":       profile.Notifications.Name,
		"notifications_build_mode":    string(profile.Notifications.BuildMode),
		"notifications_notes":         profile.Notifications.Notes,
	}
}

func capabilityString(capability ports.FeatureCapability) string {
	if capability.Status == "" {
		return string(ports.FeatureStatusStub)
	}

	return string(capability.Status)
}

func capabilityStatusSupported(status string) bool {
	capability := ports.FeatureCapability{Status: ports.FeatureStatus(status)}

	return capability.Supported()
}

// hotkeysStatus renders the hotkeys row. Hotkeys that are off on purpose,
// while Neru is stopped or an excluded app is in front, are healthy. A binding
// the platform refused is not healthy. Neither is a backend that took every
// binding but runs no listener, which is how the Wayland hotkey backend fails.
func hotkeysStatus(appState *state.AppState, hotkeys ports.HotkeyPort) (string, bool) {
	if !appState.IsEnabled() {
		return "ok (off while neru is stopped)", true
	}

	if !appState.HotkeysRegistered() {
		return "ok (off for the focused app)", true
	}

	taken, requested := appState.HotkeyCounts()

	if reporter, ok := hotkeys.(ports.HotkeyHealthReporter); ok && taken > 0 &&
		!reporter.HealthCheck() {
		return fmt.Sprintf("%d registered, but the hotkey listener is not running", taken), false
	}

	if taken == requested {
		return fmt.Sprintf("ok (%d registered)", taken), true
	}

	return fmt.Sprintf(
		"%d of %d registered. The log names the refused ones",
		taken,
		requested,
	), false
}

// eventTapStatus renders the event_tap row. A tap macOS turned off and Neru
// turned back on is healthy, and the row counts the times. One that stayed off
// is not.
func eventTapStatus(eventTap ports.EventTapPort) (string, bool) {
	activity := "idle"
	if eventTap.IsEnabled() {
		activity = "active"
	}

	if checker, ok := eventTap.(ports.EventTapLivenessChecker); ok {
		live := checker.CheckLiveness()
		if live.Stuck {
			return "off: macOS turned a tap off and it stayed off", false
		}

		if live.Reenabled > 0 {
			return fmt.Sprintf(
				"ok (%s, turned back on %d times after macOS turned it off)",
				activity,
				live.Reenabled,
			), true
		}
	}

	return "ok (" + activity + ")", true
}

// keyboardLayoutsStatus renders the keyboard_layouts row: the layouts keys are
// named against, spelled as general.kb_layout_to_use takes them, and the one
// they are named in. It reports false when the platform could not find the
// layout kb_layout_to_use names, which is a typo neru doctor should catch.
func keyboardLayoutsStatus(layouts ports.KeyboardLayouts, requested string) (string, bool) {
	if len(layouts.Names) == 0 {
		// The platform may know the layout is missing without listing any,
		// as macOS does when its main thread is too busy to list them.
		if requested != "" && layouts.Unmatched {
			return "not found: " + requested + " (layouts not read)", false
		}

		// Doctor cannot check a forced layout here, so it does not call it ok.
		// It does not fail on it either, because the keymap may still arrive.
		if requested != "" {
			return "unverified: " + requested + " (no keyboard layouts read yet)", true
		}

		return "ok (no keyboard layouts read yet)", true
	}

	list := strings.Join(layouts.Names, ", ")

	if requested != "" && layouts.Unmatched {
		return "not found: " + requested + " (layouts: " + list + ")", false
	}

	reference := layouts.Reference
	if reference == "" {
		reference = "the active layout"
	}

	return "ok (" + list + "; keys use " + reference + ")", true
}
