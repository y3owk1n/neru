// Package cursoranim glides the cursor to a target in steps, for the Linux and
// Windows system adapters.
//
// Each adapter passes its own move function for a single step. macOS has a
// separate animator because it posts drag events and counts generations.
package cursoranim
