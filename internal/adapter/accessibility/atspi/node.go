//go:build linux

package atspi

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// atspiWindow implements ax.Window for an AT-SPI frame.
type atspiWindow struct {
	ref   accRef
	valid bool
	// focusedAppID and focusedTitle are the focus at selection (empty on X11
	// and GNOME). ClickableNodes skips the frame if focus moved since, even to
	// a sibling window.
	focusedAppID string
	focusedTitle string
}

func (w *atspiWindow) Release() {}

func (w *atspiWindow) Role() string { return atspiRoleFrame }

// atspiNode is one clickable element a scan read. The visibility check and
// the UI watch use ref.
type atspiNode struct {
	ref         accRef
	id          string
	role        string
	title       string
	description string
	value       string
	identifier  string
	focused     bool
	rect        image.Rectangle
}

// clipToFrame cuts each node to the window frame, so a half-visible element is
// labeled, hit tested and clicked at the center of the part that shows. A node
// entirely outside keeps its rect, since GTK 3 puts an open menu's items under
// the window, past its edge.
func clipToFrame(nodes []*atspiNode, frame image.Rectangle) {
	for _, node := range nodes {
		if clipped, inside := element.ClipToFrame(node.rect, frame); inside {
			node.rect = clipped
		}
	}
}

// elementsFrom converts a scan's nodes, dropping any with no area.
func elementsFrom(nodes []*atspiNode) []*element.Element {
	elements := make([]*element.Element, 0, len(nodes))

	for _, node := range nodes {
		converted, err := element.NewElement(
			element.ID(node.id),
			node.rect,
			element.Role(node.role),
			element.WithClickable(true),
			element.WithTitle(node.title),
			element.WithDescription(node.description),
			element.WithValue(node.value),
			element.WithFocused(node.focused),
			element.WithIdentifier(node.identifier),
		)
		if err == nil {
			elements = append(elements, converted)
		}
	}

	return elements
}
