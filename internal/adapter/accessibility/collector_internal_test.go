package accessibility

import (
	"testing"

	"go.uber.org/goleak"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestLowerFilter_LowercasesText(t *testing.T) {
	lowered := lowerFilter(ports.ElementFilter{
		TitleContains:       "Save As",
		DescriptionContains: "Close Button",
		ValueContains:       "README.md",
		TextContainsList:    []string{"OK", "Cancel"},
	})

	if lowered.TitleContains != "save as" {
		t.Errorf("TitleContains = %q, want it lowercased", lowered.TitleContains)
	}

	if lowered.DescriptionContains != "close button" {
		t.Errorf("DescriptionContains = %q, want it lowercased", lowered.DescriptionContains)
	}

	if lowered.ValueContains != "readme.md" {
		t.Errorf("ValueContains = %q, want it lowercased", lowered.ValueContains)
	}

	want := []string{"ok", "cancel"}
	for index, text := range lowered.TextContainsList {
		if text != want[index] {
			t.Errorf("TextContainsList[%d] = %q, want %q", index, text, want[index])
		}
	}
}

func TestLowerFilter_CallerUntouched(t *testing.T) {
	original := []string{"OK"}

	lowerFilter(ports.ElementFilter{TextContainsList: original})

	if original[0] != "OK" {
		t.Errorf("caller's list = %v, want it untouched", original)
	}
}
