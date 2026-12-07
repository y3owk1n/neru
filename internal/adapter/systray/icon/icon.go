package icon

import _ "embed"

// Brand is the colored Neru tray tile as PNG bytes, for hosts that render tray
// images literally (Windows notification area, Linux SNI). The white template
// glyph would be invisible there.
//
//go:embed tray-icon.png
var Brand []byte

// Template is the macOS menu bar glyph as PNG bytes, 44x44 px (22 pt @2x),
// white on transparent. macOS tints it for light and dark menu bars.
//
//go:embed tray-icon-template.png
var Template []byte

// TemplateDisabled is the Template variant shown while Neru is paused. Same
// size and format requirements as Template.
//
//go:embed tray-icon-template-disabled.png
var TemplateDisabled []byte
