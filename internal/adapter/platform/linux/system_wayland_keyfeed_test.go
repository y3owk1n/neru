//go:build linux

package linux

import (
	"slices"
	"testing"
)

// azerty places a few characters the way French AZERTY does.
func azerty(char rune) (uint32, bool, bool) {
	switch char {
	case 'a':
		return 16, false, true // the US q key
	case '&':
		return 2, false, true
	case '1':
		return 2, true, true
	case 'm':
		return 39, false, true // the US ; key
	}

	return 0, false, false
}

func TestParseFeedKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		key           string
		resolve       LayoutKey
		wantModifiers []string
		wantCode      uint32
	}{
		// Delete erases to the left like Backspace, as on macOS and Windows.
		{name: "delete", key: "Delete", wantCode: 14},
		{name: "backspace", key: "Backspace", wantCode: 14},
		{name: "insert", key: "Insert", wantCode: 110},
		{
			name:          "ctrl delete",
			key:           "Ctrl+Delete",
			wantModifiers: []string{modNameCtrl},
			wantCode:      14,
		},
		{name: "us letter", key: "a", wantCode: 30},
		{name: "layout letter", key: "a", resolve: azerty, wantCode: 16},
		{name: "layout capital", key: "A", resolve: azerty, wantCode: 16},
		{
			name:          "layout chord",
			key:           "Ctrl+m",
			resolve:       azerty,
			wantModifiers: []string{modNameCtrl},
			wantCode:      39,
		},
		{
			name:          "layout shift",
			key:           "1",
			resolve:       azerty,
			wantModifiers: []string{modNameShift},
			wantCode:      2,
		},
		{
			name:          "shift once",
			key:           "Shift+1",
			resolve:       azerty,
			wantModifiers: []string{modNameShift},
			wantCode:      2,
		},
		{name: "named key", key: "Return", resolve: azerty, wantCode: 28},
		{name: "not on layout", key: "z", resolve: azerty, wantCode: 44},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			modifiers, code, err := ParseFeedKey(testCase.key, testCase.resolve)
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
