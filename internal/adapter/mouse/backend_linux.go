//go:build linux

package mouse

import "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux/inject"

func platformBackend() backend {
	return backend{
		isDown:     inject.IsMouseButtonDown,
		releaseAll: inject.EnsureMouseUp,
		click:      inject.ClickAtPoint,
		down:       inject.MouseDownAtPoint,
		up:         inject.MouseUpAtPoint,
		move:       inject.MoveMouseToPoint,
		scroll:     inject.ScrollAtCursor,
	}
}
