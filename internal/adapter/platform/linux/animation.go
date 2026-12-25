//go:build linux

package linux

import (
	"sync"

	"github.com/y3owk1n/neru/v2/internal/domain/motion"
)

// animationSource supplies the smooth cursor and scroll settings, set once at
// startup (internal/app/runtime_config_linux.go). Read here and by
// platform/linux/inject through CurrentAnimation. Nil means no animation.
var (
	animationSourceMu sync.RWMutex
	animationSource   motion.AnimationSource
)

// SetAnimationSource sets the source of smooth cursor and scroll settings.
func SetAnimationSource(source motion.AnimationSource) {
	animationSourceMu.Lock()
	animationSource = source
	animationSourceMu.Unlock()
}

// CurrentAnimation returns the current settings, or false if there are none.
func CurrentAnimation() (motion.Animation, bool) {
	animationSourceMu.RLock()

	source := animationSource

	animationSourceMu.RUnlock()

	if source == nil {
		return motion.Animation{}, false
	}

	return source()
}
