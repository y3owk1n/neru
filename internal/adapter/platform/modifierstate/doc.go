// Package modifierstate plans the key presses and releases that make a
// real-key backend present exactly the modifiers an action asked for.
//
// Backends that press real keys inject whatever the keyboard holds, so a plain
// scroll bound to Ctrl+J arrives as ctrl+scroll. The plan releases held keys
// that weren't asked for, presses missing ones, and undoes both after. It is
// pure so tests can drive it.
package modifierstate
