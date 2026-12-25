package config

import (
	"slices"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// removedOptions maps each option v2 removed to the option that replaces it.
var removedOptions = map[string]string{
	"general.exec_shell":                   "general.shell",
	"general.exec_shell_args":              "general.shell",
	"hints.on_mission_control_activated":   "hooks.on_mission_control_activated",
	"hints.on_mission_control_deactivated": "hooks.on_mission_control_deactivated",
}

// RefuseRemoved returns an error naming each removed option among paths and its
// replacement, or nil when there is none.
func RefuseRemoved(paths ...string) error {
	var refusals []string

	for _, path := range slices.Sorted(slices.Values(paths)) {
		if replacement, removed := removedOptions[path]; removed {
			refusals = append(refusals, path+" was removed in v2, use "+replacement+" instead")
		}
	}

	if len(refusals) == 0 {
		return nil
	}

	return derrors.New(derrors.CodeInvalidConfig, strings.Join(refusals, ". "))
}
