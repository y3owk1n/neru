package bisect

import "github.com/y3owk1n/neru/v2/internal/app/components/session"

// Context holds the state and context for bisect mode operations.
type Context struct {
	session.Selection
}
