package ports

import "context"

// ClipboardPort writes to the system clipboard. It backs the copy_text action.
//
// Implementations report derrors.CodeNotSupported when the clipboard can't be
// set, such as on Linux with none of wl-copy, xclip or xsel installed. A write
// that misses the context deadline fails, it doesn't block.
type ClipboardPort interface {
	// WriteText replaces the clipboard's contents with text.
	WriteText(ctx context.Context, text string) error
}
