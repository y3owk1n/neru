package cliutil

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// ErrUnhealthy is returned by PrintHealth when one or more components are unhealthy.
var ErrUnhealthy = errors.New("unhealthy components detected")

// IPCCommunicator handles IPC communication with the Neru daemon.
type IPCCommunicator struct {
	timeoutSec int
}

// NewIPCCommunicator creates a new IPC communicator.
func NewIPCCommunicator(timeoutSec int) *IPCCommunicator {
	return &IPCCommunicator{
		timeoutSec: timeoutSec,
	}
}

// SendCommand sends a command to the running Neru daemon.
func (c *IPCCommunicator) SendCommand(action string, args []string) (ipc.Response, error) {
	ipcClient := ipc.NewClient()

	ipcResponse, ipcResponseErr := ipcClient.SendWithTimeout(
		ipc.Command{Action: action, Args: args},
		time.Duration(c.timeoutSec)*time.Second,
	)
	if ipcResponseErr != nil {
		return ipc.Response{}, derrors.Wrap(
			ipcResponseErr,
			derrors.CodeIPCFailed,
			"failed to send command",
		)
	}

	return ipcResponse, nil
}

// HandleResponse processes an IPC response and handles success/error cases.
func (c *IPCCommunicator) HandleResponse(cmd *cobra.Command, ipcResponse ipc.Response) error {
	if !ipcResponse.Success {
		if ipcResponse.Code != "" {
			code := derrors.CodeIPCFailed
			if ipcResponse.Code == ipc.CodeVersionMismatch {
				code = derrors.CodeVersionMismatch
			}

			return derrors.Newf(
				code,
				"%s (code: %s)",
				ipcResponse.Message,
				ipcResponse.Code,
			)
		}

		return derrors.New(derrors.CodeIPCFailed, ipcResponse.Message)
	}

	cmd.Println(ipcResponse.Message)

	return nil
}

// SendAndHandle combines sending a command and handling the response.
func (c *IPCCommunicator) SendAndHandle(cmd *cobra.Command, action string, args []string) error {
	ipcResponse, err := c.SendCommand(action, args)
	if err != nil {
		return err
	}

	return c.HandleResponse(cmd, ipcResponse)
}

// OutputFormatter handles formatted output for CLI commands.
type OutputFormatter struct{}

// NewOutputFormatter creates a new output formatter.
func NewOutputFormatter() *OutputFormatter {
	return &OutputFormatter{}
}

// PrintJSON prints a command's payload as indented JSON for scripts, without
// the IPC envelope. Failures are reported through stderr and the exit status.
func (f *OutputFormatter) PrintJSON(cmd *cobra.Command, data any) error {
	encoded, encodeErr := json.MarshalIndent(data, "", "  ")
	if encodeErr != nil {
		return derrors.Wrap(
			encodeErr,
			derrors.CodeSerializationFailed,
			"failed to marshal command output",
		)
	}

	cmd.Println(string(encoded))

	return nil
}

// PrintStatus prints status information in a formatted way.
func (f *OutputFormatter) PrintStatus(cmd *cobra.Command, data any) error {
	cmd.Println("Neru Status:")

	statusData, ok := data.(map[string]any)
	if !ok {
		jsonData, jsonDataErr := json.MarshalIndent(data, "  ", "  ")
		if jsonDataErr != nil {
			return derrors.Wrap(
				jsonDataErr,
				derrors.CodeSerializationFailed,
				"failed to marshal status data",
			)
		}

		cmd.Println(string(jsonData))

		return nil
	}

	if enabled, ok := statusData["enabled"].(bool); ok {
		status := "stopped"
		if enabled {
			status = "running"
		}

		cmd.Println("  Status: " + status)
	}

	if mode, ok := statusData["mode"].(string); ok {
		cmd.Println("  Mode: " + mode)
	}

	if configPath, ok := statusData["config"].(string); ok {
		cmd.Println("  Config: " + configPath)
	}

	if capabilities, ok := statusData["capabilities"].(map[string]any); ok &&
		len(capabilities) > 0 {
		cmd.Println("  Platform: " + stringValue(capabilities["platform"]))
	}

	printProfile(cmd, statusData["profile"])
	printToggles(cmd, statusData)

	return nil
}

// PrintHealth prints health check results.
func (f *OutputFormatter) PrintHealth(cmd *cobra.Command, response ipc.Response) error {
	success := response.Success

	healthData, ok := response.Data.(map[string]any)
	if !ok {
		if success {
			cmd.Println("✅ All systems operational")

			return nil
		}

		// A daemon that refuses (another version, say) sends only a message.
		line := "  ⚠️  Health check returned errors"
		if response.Message != "" {
			line += ": " + response.Message + " (code: " + response.Code + ")"
		}

		cmd.Println(line)

		return ErrUnhealthy
	}

	cmd.Println("Daemon status:")

	if version, ok := healthData["version"].(string); ok && version != "" {
		cmd.Println("  Version:  " + version)
	}

	if configPath, ok := healthData["config"].(string); ok && configPath != "" {
		cmd.Println("  Config:   " + configPath)
	}

	if mode, ok := healthData["mode"].(string); ok && mode != "" {
		cmd.Println("  Mode:     " + mode)
	}

	if capabilities, ok := healthData["capabilities"].(map[string]any); ok {
		if platform := stringValue(capabilities["platform"]); platform != "" {
			cmd.Println("  Platform: " + platform)
		}
	}

	printProfile(cmd, healthData["profile"])
	printOverlayBackend(cmd, healthData["capabilities"])
	printDarkMode(cmd, healthData["capabilities"])
	printNotifications(cmd, healthData["capabilities"])
	printFocusedApp(cmd, healthData["capabilities"])

	cmd.Println()

	components, hasComponents := healthData["components"].(map[string]any)
	if !hasComponents {
		if success {
			cmd.Println("  ✅ All systems operational")

			return nil
		}

		cmd.Println("  ⚠️  Health check returned errors")

		return ErrUnhealthy
	}

	switch {
	case !success:
		cmd.Println("  ⚠️  Some components are unhealthy")
	case hasHealthWarning(components):
		cmd.Println("  ✅ All components healthy, with warnings")
	default:
		cmd.Println("  ✅ All components healthy")
	}

	cmd.Println()
	// Sorted for stable output.
	keys := sortedKeys(components)

	componentWidth := maxComponentWidth(keys)
	for _, key := range keys {
		value := components[key]

		status := "ok"
		if strVal, ok := value.(string); ok {
			status = strVal
		}

		switch {
		case isHealthyHealthStatus(key, status):
			cmd.Printf("  ✅ %-*s %s\n", componentWidth, key, status)
		case isOptionalHealthComponent(key):
			cmd.Printf("  ⚠️  %-*s %s\n", componentWidth, key, status)
		default:
			cmd.Printf("  ❌ %-*s %s\n", componentWidth, key, status)
		}
	}

	if !success {
		return ErrUnhealthy
	}

	return nil
}

// sortedKeys returns the keys of a map sorted alphabetically.
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	return keys
}

func stringValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}

	return ""
}

func maxComponentWidth(keys []string) int {
	width := 24
	for _, key := range keys {
		if len(key) > width {
			width = len(key)
		}
	}

	return width
}

func isHealthyHealthStatus(componentKey, status string) bool {
	if strings.HasPrefix(status, "ok") || status == "supported" || status == "headless" {
		return true
	}

	if componentKey == "capability.platform" {
		switch status {
		case "darwin", "linux", "windows":
			return true
		}
	}

	return false
}

// isOptionalHealthComponent reports whether a failing component is only a
// warning. Most modes work without Screen Recording.
func isOptionalHealthComponent(componentKey string) bool {
	return componentKey == "screen_recording"
}

// hasHealthWarning reports whether an optional component is failing.
func hasHealthWarning(components map[string]any) bool {
	for key, value := range components {
		status, _ := value.(string)
		if isOptionalHealthComponent(key) && !isHealthyHealthStatus(key, status) {
			return true
		}
	}

	return false
}

// printDarkMode prints a "Dark Mode:" line when dark_mode_detection_detail is
// set (Linux only): the live state and source, or a fix hint when no source is
// reachable.
func printDarkMode(cmd *cobra.Command, rawCapabilities any) {
	capabilities, ok := rawCapabilities.(map[string]any)
	if !ok {
		return
	}

	detail := stringValue(capabilities["dark_mode_detection_detail"])
	if detail == "" {
		return
	}

	cmd.Println("  Dark Mode: " + detail)
}

// printOverlayBackend prints an "Overlay backend:" line from overlay_detail.
// The profile's Overlay line is the planned backend. This line is the one
// drawing now, such as Direct2D or the GDI fallback on Windows.
func printOverlayBackend(cmd *cobra.Command, rawCapabilities any) {
	capabilities, ok := rawCapabilities.(map[string]any)
	if !ok {
		return
	}

	detail := stringValue(capabilities["overlay_detail"])
	if detail == "" {
		return
	}

	cmd.Println("  Overlay backend: " + detail)
}

// printNotifications prints a "Notifications:" line when notifications_detail
// is set, which happens only when notifications are unavailable. On Linux it
// says which daemon to install.
func printNotifications(cmd *cobra.Command, rawCapabilities any) {
	capabilities, ok := rawCapabilities.(map[string]any)
	if !ok {
		return
	}

	detail := stringValue(capabilities["notifications_detail"])
	if detail == "" {
		return
	}

	cmd.Println("  Notifications: " + detail)
}

// printFocusedApp prints a "Focused app:" line when process_detail is set,
// which happens when the focused app lookup returned nothing. The status says
// "stub" both when the subsystem is missing and when nothing is focused. This
// line tells them apart.
func printFocusedApp(cmd *cobra.Command, rawCapabilities any) {
	capabilities, ok := rawCapabilities.(map[string]any)
	if !ok {
		return
	}

	detail := stringValue(capabilities["process_detail"])
	if detail == "" {
		return
	}

	cmd.Println("  Focused app: " + detail)
}

// Status payload keys for the runtime toggles.
const (
	keyScrollInverted        = "scroll_inverted"
	keyHiddenForScreenShare  = "hidden_for_screen_share"
	keyCursorFollowSelection = "cursor_follow_selection"
)

// printToggles prints the runtime toggles a toggle-* command can change. A
// toggle with no state is skipped. cursor-follow-selection only exists while a
// mode runs.
func printToggles(cmd *cobra.Command, statusData map[string]any) {
	toggles := []struct {
		label string
		key   string
	}{
		{"Scroll inverted", keyScrollInverted},
		{"Screen share hidden", keyHiddenForScreenShare},
		{"Cursor follows selection", keyCursorFollowSelection},
	}

	for _, toggle := range toggles {
		value, ok := statusData[toggle.key].(bool)
		if !ok {
			continue
		}

		cmd.Println("  " + toggle.label + ": " + yesNo(value))
	}
}

// yesNo renders a toggle state for a human reader.
func yesNo(value bool) string {
	if value {
		return "yes"
	}

	return "no"
}

func printProfile(cmd *cobra.Command, rawProfile any) {
	profile, ok := rawProfile.(map[string]any)
	if !ok || len(profile) == 0 {
		return
	}

	if primaryModifier := stringValue(profile["primary_modifier"]); primaryModifier != "" {
		cmd.Println("  Primary:  " + primaryModifier)
	}

	if displayServer := stringValue(profile["display_server"]); displayServer != "" {
		cmd.Println("  Display:  " + displayServer)
	}

	profileLines := []string{
		profileBackendLine("accessibility", profile),
		profileBackendLine("hotkeys", profile),
		profileBackendLine("keyboard_capture", profile),
		profileBackendLine("overlay", profile),
		profileBackendLine("notifications", profile),
	}

	for _, profileLine := range profileLines {
		if profileLine == "" {
			continue
		}

		cmd.Println("  " + profileLine)
	}
}

func profileBackendLine(name string, profile map[string]any) string {
	backend := stringValue(profile[name+"_backend"])

	buildMode := stringValue(profile[name+"_build_mode"])
	if backend == "" && buildMode == "" {
		return ""
	}

	label := profileLabel(name)
	if buildMode == "" {
		return label + ": " + backend
	}

	if backend == "" {
		return label + ": " + buildMode
	}

	return label + ": " + backend + " (" + buildMode + ")"
}

func profileLabel(name string) string {
	switch name {
	case "":
		return ""
	case "keyboard_capture":
		return "Keyboard"
	default:
		return strings.ToUpper(name[:1]) + strings.ReplaceAll(name[1:], "_", " ")
	}
}
