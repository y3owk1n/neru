// Package ax is the contract every accessibility backend implements.
//
// It is a leaf package, imported by the backends and by the adapter that picks
// one, so neither side imports the other. A method a platform can't support
// stays in the contract and returns derrors.CodeNotSupported.
package ax
