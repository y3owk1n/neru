// Package badge holds the platform-neutral badge geometry and color math used
// by the Linux (Cairo) and Windows (GDI) overlays and the shared render
// styles, so sizing and color parsing match across platforms. Text is measured
// by the platform's text layer where it can be (TextWidth, FontFit) and
// estimated from the font size where it can't.
package badge
