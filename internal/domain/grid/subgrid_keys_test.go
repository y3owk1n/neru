package grid_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/grid"
)

func TestSubgridKeys(t *testing.T) {
	testCases := []struct {
		name string
		keys string
		want string
	}{
		{
			name: "surrounding whitespace is not a key",
			keys: "  asdf  ",
			want: "ASDF",
		},
		{
			name: "a key listed twice is one key",
			keys: "aabcdefgh",
			want: "ABCDEFGH",
		},
		{
			name: "a repeat is dropped whichever case it is written in",
			keys: "aAbB",
			want: "AB",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := string(
				grid.SubgridKeys(testCase.keys, grid.MaxKeyIndex),
			); got != testCase.want {
				t.Errorf("SubgridKeys(%q) = %q, want %q", testCase.keys, got, testCase.want)
			}
		})
	}
}
