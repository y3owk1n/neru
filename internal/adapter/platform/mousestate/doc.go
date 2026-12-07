// Package mousestate tracks which mouse buttons Neru is holding down. Backends
// use it to pick press or release for a toggle, emit drags while a button is
// held, and release everything on idle.
package mousestate
