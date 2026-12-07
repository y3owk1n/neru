// Package bisect narrows a rectangle that starts as the screen. Each cut
// keeps one half or one quadrant, and the cursor sits at its center.
//
// Region holds all the state, a rectangle and the stack it was cut from.
// Backtrack restores the previous one.
package bisect
