package architecture_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// nativeKeyEventEmitters lists the native sources that printf the synthetic
// "__keyup_"/"__modifier_" wire events, since C and Objective-C can't import
// internal/domain/keyvocab. Each entry lists the prefixes that file emits.
var nativeKeyEventEmitters = map[string][]string{
	"internal/adapter/platform/linux/overlay_wayland.c": {
		keyvocab.KeyUpPrefix,
		keyvocab.ModifierTogglePrefix,
	},
	"internal/adapter/platform/darwin/eventtap_darwin.m": {
		keyvocab.KeyUpPrefix,
		keyvocab.ModifierTogglePrefix,
	},
}

// If an emitter was renamed or stopped emitting, update nativeKeyEventEmitters.
func TestKeyEmittersMatchKeyvocab(t *testing.T) {
	t.Parallel()

	root := findRepoRoot(t)

	for relPath, prefixes := range nativeKeyEventEmitters {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relPath)))
		if err != nil {
			t.Errorf(
				"%s: cannot read native key-event emitter (renamed?): %v — update nativeKeyEventEmitters",
				relPath,
				err,
			)

			continue
		}

		source := string(content)
		for _, prefix := range prefixes {
			if !strings.Contains(source, prefix) {
				t.Errorf(
					"%s: does not contain wire prefix %q from internal/domain/keyvocab; "+
						"the native emitter and the Go vocabulary must use the same spelling",
					relPath, prefix,
				)
			}
		}
	}
}
