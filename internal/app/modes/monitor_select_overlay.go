package modes

import (
	"strings"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// monitorSelectFrame builds the picker frame: one target per display, with
// how much of its label the input matches. The overlay decides whether it can
// draw it.
func (h *handlerState) monitorSelectFrame() ports.MonitorSelectFrame {
	input := h.monitorSelect.Input()

	selectedName := ""
	if selected := h.monitorSelect.Selected(); selected != nil {
		selectedName = selected.Name
	}

	sessionTargets := h.monitorSelect.Targets()

	targets := make([]ports.MonitorSelectTarget, 0, len(sessionTargets))
	for _, target := range sessionTargets {
		targets = append(targets, ports.MonitorSelectTarget{
			Bounds:           target.Bounds,
			Label:            target.Label,
			Name:             target.Name,
			Selected:         target.Name == selectedName,
			MatchedPrefixLen: matchedPrefixLength(target.Label, input),
		})
	}

	return ports.MonitorSelectFrame{Targets: targets}
}

// matchedPrefixLength returns how many leading runes of label input matches,
// ignoring case, or 0 if it isn't a prefix.
func matchedPrefixLength(label, input string) int {
	if input == "" {
		return 0
	}

	labelRunes := []rune(label)
	inputRunes := []rune(strings.ToLower(input))
	labelFolded := []rune(strings.ToLower(label))

	if len(inputRunes) > len(labelRunes) {
		return 0
	}

	for idx := range inputRunes {
		if labelFolded[idx] != inputRunes[idx] {
			return 0
		}
	}

	return len(inputRunes)
}

// redrawMonitorSelect redraws the whole picker. There's no incremental path.
func (h *handlerState) redrawMonitorSelect() {
	if h.monitorSelect == nil {
		return
	}

	h.redrawFrame(h.monitorSelectFrame(), "redraw monitor_select overlay")
}
