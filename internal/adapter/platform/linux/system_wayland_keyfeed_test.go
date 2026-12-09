//go:build linux

package linux

import (
	"slices"
	"testing"
)

func TestParseFeedKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		key           string
		wantModifiers []string
		wantCode      uint32
	}{
		// Delete erases to the left like Backspace, as on macOS and Windows.
		{key: "Delete", wantCode: 14},
		{key: "Backspace", wantCode: 14},
		{key: "Insert", wantCode: 110},
		{key: "Ctrl+Delete", wantModifiers: []string{"ctrl"}, wantCode: 14},
	}

	for _, testCase := range tests {
		t.Run(testCase.key, func(t *testing.T) {
			t.Parallel()

			modifiers, code, err := ParseFeedKey(testCase.key)
			if err != nil {
				t.Fatalf("ParseFeedKey(%q) error = %v", testCase.key, err)
			}

			if code != testCase.wantCode || !slices.Equal(modifiers, testCase.wantModifiers) {
				t.Errorf("ParseFeedKey(%q) = %v, %d, want %v, %d",
					testCase.key, modifiers, code, testCase.wantModifiers, testCase.wantCode)
			}
		})
	}
}
