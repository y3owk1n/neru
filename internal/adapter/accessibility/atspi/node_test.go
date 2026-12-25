//go:build linux

package atspi

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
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

func TestClipToFrame(t *testing.T) {
	t.Parallel()

	frame := image.Rect(100, 100, 500, 400)

	tests := []struct {
		name  string
		frame image.Rectangle
		rect  image.Rectangle
		want  image.Rectangle
	}{
		{"inside", frame, image.Rect(150, 150, 250, 200), image.Rect(150, 150, 250, 200)},
		{
			"past the right edge",
			frame,
			image.Rect(400, 150, 700, 200),
			image.Rect(400, 150, 500, 200),
		},
		{
			"past the bottom edge",
			frame,
			image.Rect(150, 350, 250, 450),
			image.Rect(150, 350, 250, 400),
		},
		{"outside", frame, image.Rect(600, 150, 700, 200), image.Rect(600, 150, 700, 200)},
		{
			"unknown frame",
			image.Rectangle{},
			image.Rect(400, 150, 700, 200),
			image.Rect(400, 150, 700, 200),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			node := &atspiNode{rect: testCase.rect}
			clipToFrame([]*atspiNode{node}, testCase.frame)

			if node.rect != testCase.want {
				t.Errorf("rect = %v, want %v", node.rect, testCase.want)
			}
		})
	}
}
