package ipcctrl

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/app/services"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/describe"
)

// actionServiceMissing is the reply to a query when the action service isn't
// wired.
var actionServiceMissing = ipc.Response{
	Success: false,
	Message: msgActionServiceNotAvailable,
	Code:    ipc.CodeActionFailed,
}

// handleQueryDisplays handles `neru query displays`.
func (h *InfoHandler) handleQueryDisplays(ctx context.Context, _ ipc.Command) ipc.Response {
	if h.actionService == nil {
		return actionServiceMissing
	}

	displays, err := h.actionService.Displays(ctx)
	if err != nil {
		return queryFailedResponse("displays", err)
	}

	data := ipc.DisplaysData{Displays: make([]ipc.DisplayData, len(displays))}
	for idx, display := range displays {
		data.Displays[idx] = ipc.DisplayData{
			Name:   display.Name,
			X:      display.Bounds.Min.X,
			Y:      display.Bounds.Min.Y,
			Width:  display.Bounds.Dx(),
			Height: display.Bounds.Dy(),
			Scale:  display.Scale,
		}
	}

	return ipc.Response{Success: true, Message: "displays retrieved", Data: data, Code: ipc.CodeOK}
}

// handleQueryCursor handles `neru query cursor`. It fails if displays can't be
// listed, since every backend supports both or neither.
func (h *InfoHandler) handleQueryCursor(ctx context.Context, _ ipc.Command) ipc.Response {
	if h.actionService == nil {
		return actionServiceMissing
	}

	point, err := h.actionService.ObservedCursorPosition(ctx)
	if err != nil {
		return queryFailedResponse("cursor", err)
	}

	displays, err := h.actionService.Displays(ctx)
	if err != nil {
		return queryFailedResponse("cursor", err)
	}

	data := ipc.CursorData{X: point.X, Y: point.Y}

	index, found := displayAt(displays, point)
	if found {
		data.Display = &displays[index].Name
		data.DisplayIndex = &index
	}

	return ipc.Response{Success: true, Message: "cursor retrieved", Data: data, Code: ipc.CodeOK}
}

// handleQueryWindow handles `neru query window`. The payload is null when no
// window has focus.
func (h *InfoHandler) handleQueryWindow(ctx context.Context, _ ipc.Command) ipc.Response {
	if h.actionService == nil {
		return actionServiceMissing
	}

	bounds, found, err := h.actionService.FocusedWindowBounds(ctx)
	if err != nil {
		return queryFailedResponse("window", err)
	}

	resp := ipc.Response{Success: true, Message: "window retrieved", Code: ipc.CodeOK}
	if found {
		resp.Data = ipc.WindowData{
			X:      bounds.Min.X,
			Y:      bounds.Min.Y,
			Width:  bounds.Dx(),
			Height: bounds.Dy(),
		}
	}

	return resp
}

// handleQueryApp handles `neru query app`. It returns the same identity that
// per app config matches against.
func (h *InfoHandler) handleQueryApp(ctx context.Context, _ ipc.Command) ipc.Response {
	if h.actionService == nil {
		return actionServiceMissing
	}

	bundleID, err := h.actionService.FocusedAppBundleID(ctx)
	if err != nil {
		return queryFailedResponse("app", err)
	}

	return ipc.Response{
		Success: true,
		Message: "app retrieved",
		Data:    ipc.AppData{BundleID: bundleID},
		Code:    ipc.CodeOK,
	}
}

// handleDescribe handles `neru describe`. It returns every word this build
// reads. It reads no state, so it works while stopped.
func (h *InfoHandler) handleDescribe(_ context.Context, _ ipc.Command) ipc.Response {
	return ipc.Response{
		Success: true,
		Message: "description retrieved",
		Data:    describe.Manifest(),
		Code:    ipc.CodeOK,
	}
}

// displayAt returns the index of the first display, in enumeration order,
// whose bounds hold point.
func displayAt(displays []services.Display, point image.Point) (int, bool) {
	for idx, display := range displays {
		if point.In(display.Bounds) {
			return idx, true
		}
	}

	return 0, false
}

// queryFailedResponse reports a failed query. Unsupported platforms return
// ERR_NOT_SUPPORTED, so scripts can tell that from a one-off failure.
func queryFailedResponse(query string, err error) ipc.Response {
	code := ipc.CodeActionFailed
	if derrors.IsNotSupported(err) {
		code = ipc.CodeNotSupported
	}

	return ipc.Response{
		Success: false,
		Message: "failed to query " + query + ": " + err.Error(),
		Code:    code,
	}
}
