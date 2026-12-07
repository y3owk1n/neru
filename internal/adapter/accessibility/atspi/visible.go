//go:build linux

package atspi

import (
	"context"
	"image"
	"sync"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/internal/adapter/accessibility/ax"
)

// atspiMaxHitSteps bounds the hit test descent and the walk back up. It only
// stops a looping tree.
const atspiMaxHitSteps = 64

// atspiNullPath is the object path AT-SPI returns for "no accessible".
const atspiNullPath = dbus.ObjectPath("/org/a11y/atspi/null")

// visibleCheckFor reports whether hints.visible_check_enabled is set for
// appID.
func (c *Client) visibleCheckFor(appID string) bool {
	if c.settingsSource == nil {
		return false
	}

	cfg := c.settingsSource()

	return cfg != nil && cfg.ShouldEnableVisibleCheckForApp(appID)
}

// visibleNodes drops nodes covered by something else in the window, for
// hints.visible_check_enabled. A node stays if its center hits it or a child.
// The app hit tests only its widgets, so other windows never count. Hit tests
// run in parallel, capped like Collection reads.
func (c *Client) visibleNodes(
	ctx context.Context,
	conn *dbus.Conn,
	frame accRef,
	nodes []ax.Node,
	place placement,
) []ax.Node {
	keep := make([]bool, len(nodes))
	sem := make(chan struct{}, collectionMaxWorkers)

	var waitGroup sync.WaitGroup

	for index, node := range nodes {
		atspi, ok := node.(*atspiNode)
		if !ok || ctx.Err() != nil {
			keep[index] = true

			continue
		}

		waitGroup.Add(1)

		sem <- struct{}{}

		go func(slot int, node *atspiNode) {
			defer waitGroup.Done()
			defer func() { <-sem }()

			// The scan may have been canceled while waiting for a slot.
			if ctx.Err() != nil {
				keep[slot] = true

				return
			}

			bounds := node.rect.Sub(place.offset)
			center := image.Pt(bounds.Min.X+bounds.Dx()/2, bounds.Min.Y+bounds.Dy()/2)

			keep[slot] = c.hitReaches(ctx, conn, frame, node.ref, center, place.coordType)
		}(index, atspi)
	}

	waitGroup.Wait()

	kept := nodes[:0]

	for index, node := range nodes {
		if keep[index] {
			kept = append(kept, node)
		}
	}

	return kept
}

// hitReaches reports whether the deepest element at point is target or inside
// it. Firefox, Qt and GTK 3 descend one level at a time. Chromium jumps to the
// leaf, so the walk up finds target. GTK 4 returns nothing. A failed read keeps
// the element.
func (c *Client) hitReaches(
	ctx context.Context,
	conn *dbus.Conn,
	frame, target accRef,
	point image.Point,
	coordType uint32,
) bool {
	current := frame

	for range atspiMaxHitSteps {
		next, found, err := c.accessibleAtPoint(ctx, conn, current, point, coordType)
		if err != nil {
			return true
		}

		if !found || next == current {
			break
		}

		if next == target {
			return true
		}

		current = next
	}

	if current == frame {
		return true
	}

	for range atspiMaxHitSteps {
		parent, found, err := c.parent(ctx, conn, current)
		if err != nil {
			return true
		}

		if !found || parent == frame {
			return false
		}

		if parent == target {
			return true
		}

		current = parent
	}

	return false
}

// accessibleAtPoint returns ref's child at point, false if none, or an error
// if the app doesn't reply.
func (c *Client) accessibleAtPoint(
	ctx context.Context,
	conn *dbus.Conn,
	ref accRef,
	point image.Point,
	coordType uint32,
) (accRef, bool, error) {
	callCtx, cancel := context.WithTimeout(ctx, atspiCallTimeout)
	defer cancel()

	var hit accRef

	err := conn.Object(ref.Name, ref.Path).CallWithContext(callCtx,
		atspiComponentIfc+".GetAccessibleAtPoint", 0,
		int32(point.X), int32(point.Y), coordType).Store(&hit)
	if err != nil {
		c.noteCallErr(ctx, err)

		return accRef{}, false, err
	}

	return hit, hit.Name != "" && hit.Path != atspiNullPath, nil
}

// parent returns ref's parent, false if none, or an error if the app doesn't
// reply.
func (c *Client) parent(ctx context.Context, conn *dbus.Conn, ref accRef) (accRef, bool, error) {
	callCtx, cancel := context.WithTimeout(ctx, atspiCallTimeout)
	defer cancel()

	var value dbus.Variant

	err := conn.Object(ref.Name, ref.Path).CallWithContext(callCtx, atspiPropertiesGet, 0,
		atspiAccessibleIfc, "Parent").Store(&value)
	if err != nil {
		c.noteCallErr(ctx, err)

		return accRef{}, false, err
	}

	var parent accRef

	err = value.Store(&parent)
	if err != nil {
		return accRef{}, false, err
	}

	return parent, parent.Name != "" && parent.Path != atspiNullPath, nil
}
