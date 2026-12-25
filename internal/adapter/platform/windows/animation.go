//go:build windows

package windows

import (
	"sync"

	"github.com/y3owk1n/neru/v2/internal/domain/motion"
)

// animationSource supplies the smooth cursor and scroll settings. Set once at
// startup (internal/app/runtime_config_windows.go). Nil means callers make the
// direct, unanimated move.
var (
	animationSourceMu sync.RWMutex
	animationSource   motion.AnimationSource
)

// SetAnimationSource sets where the Windows cursor and scroll paths read the
// smooth cursor and scroll settings.
func SetAnimationSource(source motion.AnimationSource) {
	animationSourceMu.Lock()
	animationSource = source
	animationSourceMu.Unlock()
}

// currentAnimation returns the current settings, and false when no source is
// wired or the source has none.
func currentAnimation() (motion.Animation, bool) {
	animationSourceMu.RLock()

	source := animationSource

	animationSourceMu.RUnlock()

	if source == nil {
		return motion.Animation{}, false
	}

	return source()
}
