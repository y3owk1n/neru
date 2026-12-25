package modecmd

import (
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// Render writes an activation back into arguments, the inverse of [Parse].
// The mode name is left out. A custom activation's declared name goes first,
// where parsing expects it.
func Render(activation Activation) []string {
	args := make([]string, 0, len(descriptors)+1)

	if activation.Mode == domain.ModeCustom && activation.Name != "" {
		args = append(args, activation.Name)
	}

	for _, descriptor := range descriptors {
		args = append(args, descriptor.render(activation)...)
	}

	return args
}
