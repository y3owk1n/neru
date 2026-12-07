// Package fontgeneric maps a font family name to the family to ask the font
// system for. Generic aliases (sans, serif, mono) map to the platform's face,
// and any other name passes through.
//
// The parsing is shared. Each backend only supplies its concrete sans, serif
// and mono families. See ADR 0007.
package fontgeneric
