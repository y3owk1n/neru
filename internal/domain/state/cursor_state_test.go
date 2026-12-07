package state_test

import (
	"testing"

	"github.com/y3owk1n/neru/internal/domain/state"
)

func TestCursorState_Reset(t *testing.T) {
	cursorState := state.NewCursorState()

	cursorState.MarkActionPerformed()

	if !cursorState.WasActionPerformed() {
		t.Fatal("WasActionPerformed() = false after MarkActionPerformed()")
	}

	cursorState.Reset()

	if cursorState.WasActionPerformed() {
		t.Error("WasActionPerformed() = true after Reset()")
	}
}
