// Package overlay implements ports.OverlayPort. Adapter wraps a
// manager.Interface and turns domain models into render models. The manager
// subpackage holds the contract, darwin, linux and windows implement it, and
// the render subpackages draw. Init builds the process-wide manager.
package overlay
