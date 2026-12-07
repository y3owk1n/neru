//go:build linux

package atspi

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/internal/domain/element"
)

// Every attribute is kept, and a node with no area is dropped.
func TestElementsFrom(t *testing.T) {
	t.Parallel()

	got := elementsFrom([]*atspiNode{
		{
			id:          "/org/a11y/1@:1.5",
			role:        atspiRolePushButton,
			title:       "Open",
			description: "Open a document",
			value:       "on",
			identifier:  "open-button",
			focused:     true,
			rect:        image.Rect(10, 20, 110, 60),
		},
		{id: "/org/a11y/2@:1.5", role: atspiRolePushButton, rect: image.Rect(5, 5, 5, 5)},
	})

	if len(got) != 1 {
		t.Fatalf(
			"elementsFrom() returned %d elements, want 1 (the one with no area dropped)",
			len(got),
		)
	}

	elem := got[0]

	checks := []struct {
		name      string
		got, want any
	}{
		{"ID", elem.ID(), element.ID("/org/a11y/1@:1.5")},
		{"Bounds", elem.Bounds(), image.Rect(10, 20, 110, 60)},
		{"Role", elem.Role(), element.Role(atspiRolePushButton)},
		{"Title", elem.Title(), "Open"},
		{"Description", elem.Description(), "Open a document"},
		{"Value", elem.Value(), "on"},
		{"Identifier", elem.Identifier(), "open-button"},
		{"IsFocused", elem.IsFocused(), true},
		{"IsClickable", elem.IsClickable(), true},
	}

	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s() = %v, want %v", check.name, check.got, check.want)
		}
	}
}
