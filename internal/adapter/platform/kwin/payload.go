//go:build linux

package kwin

import (
	"image"
	"strconv"
	"strings"
)

// Wire format from the KWin script. One comma-separated string, since KWin
// JavaScript number marshaling is unreliable.

const (
	// UpdateActiveWindow payload is
	// "x,y,w,h,resourceClass,resourceName,caption". The first 4 are required.
	// Caption goes last since it may contain commas.
	payloadParts    = 7
	payloadMinParts = 4

	// Optional identity fields. KWin builds the foreign-toplevel app_id from
	// either class or name, so both are sent.
	payloadClassField = 4
	payloadNameField  = 5
	payloadTitleField = 6
)

// parseWindowPayload parses a script push. It returns false for too few
// fields, a non-numeric coordinate, or an empty area, and the caller keeps its
// current window.
func parseWindowPayload(payload string) (Window, bool) {
	parts := strings.SplitN(payload, ",", payloadParts)
	if len(parts) < payloadMinParts {
		return Window{}, false
	}

	originX, errX := strconv.Atoi(strings.TrimSpace(parts[0]))
	originY, errY := strconv.Atoi(strings.TrimSpace(parts[1]))
	width, errW := strconv.Atoi(strings.TrimSpace(parts[2]))
	height, errH := strconv.Atoi(strings.TrimSpace(parts[3]))

	if errX != nil || errY != nil || errW != nil || errH != nil {
		return Window{}, false
	}

	if width <= 0 || height <= 0 {
		return Window{}, false
	}

	return Window{
		Rect:  image.Rect(originX, originY, originX+width, originY+height),
		Class: payloadField(parts, payloadClassField),
		Name:  payloadField(parts, payloadNameField),
		Title: payloadField(parts, payloadTitleField),
	}, true
}

// payloadField returns an optional trailing field, or "" if absent.
func payloadField(parts []string, index int) string {
	if index >= len(parts) {
		return ""
	}

	return parts[index]
}
