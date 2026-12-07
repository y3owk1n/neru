// Package tap is the contract every event tap backend implements. It's a leaf
// package so backends and the adapter that picks one don't import each other,
// like accessibility/ax. It also holds KeyTimer, shared by Linux and Windows.
package tap
