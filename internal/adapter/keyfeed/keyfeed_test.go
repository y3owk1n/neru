package keyfeed_test

import (
	"context"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/keyfeed"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

const shiftA = "Shift+A"

func TestNormalizeKeyForFeed(t *testing.T) {
	testCases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:    "single uppercase letter",
			input:   "A",
			want:    shiftA,
			wantErr: false,
		},
		{
			name:    "single lowercase letter",
			input:   "a",
			want:    "a",
			wantErr: false,
		},
		{
			name:    "uppercase with explicit shift",
			input:   shiftA,
			want:    shiftA,
			wantErr: false,
		},
		{
			name:    "single uppercase with leading space",
			input:   " B",
			want:    "Shift+B",
			wantErr: false,
		},
		{
			name:    "single uppercase with trailing space",
			input:   "B ",
			want:    "Shift+B",
			wantErr: false,
		},
		{
			name:    "named key lowercase",
			input:   "enter",
			want:    "Enter",
			wantErr: false,
		},
		{
			name:    "named key uppercase",
			input:   "Escape",
			want:    "Escape",
			wantErr: false,
		},
		{
			name:    "empty string returns error",
			input:   "",
			want:    "",
			wantErr: true,
		},
		{
			name:    "unknown modifier is refused",
			input:   "hyper+a",
			wantErr: true,
		},
		{
			name:    "unknown modifier after a known one is refused",
			input:   "Ctrl+fn+a",
			wantErr: true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := keyfeed.NormalizeKeyForFeed(testCase.input)

			if testCase.wantErr {
				if !derrors.IsCode(err, derrors.CodeInvalidInput) {
					t.Errorf(
						"NormalizeKeyForFeed(%q) = %v, want CodeInvalidInput",
						testCase.input,
						err,
					)
				}

				return
			}

			if err != nil {
				t.Errorf("NormalizeKeyForFeed(%q) unexpected error: %v", testCase.input, err)

				return
			}

			if got != testCase.want {
				t.Errorf(
					"NormalizeKeyForFeed(%q) = %q, want %q",
					testCase.input,
					got,
					testCase.want,
				)
			}
		})
	}
}

func TestAdapter_FeedEmptyKey(t *testing.T) {
	adapter := keyfeed.NewAdapter(nil)

	err := adapter.Feed(t.Context(), "   ")
	if err == nil {
		t.Fatal("Feed(\"   \") = nil, want an error")
	}

	if !derrors.IsCode(err, derrors.CodeInvalidInput) {
		t.Errorf("Feed(\"   \") code = %v, want CodeInvalidInput", err)
	}
}

func TestAdapter_FeedCanceledContext(t *testing.T) {
	adapter := keyfeed.NewAdapter(nil)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := adapter.Feed(ctx, "a")
	if !derrors.IsCode(err, derrors.CodeContextCanceled) {
		t.Errorf("Feed on canceled context = %v, want CodeContextCanceled", err)
	}
}

// Every spelling of the cmd modifier reaches the backend as the one it parses.
func TestNormalizeKeyForFeed_CmdAliases(t *testing.T) {
	want, err := keyfeed.NormalizeKeyForFeed("Cmd+a")
	if err != nil {
		t.Fatalf("NormalizeKeyForFeed(Cmd+a): %v", err)
	}

	for _, input := range []string{"win+a", "super+a", "meta+a", "command+a", "LeftCmd+a"} {
		got, err := keyfeed.NormalizeKeyForFeed(input)
		if err != nil || got != want {
			t.Errorf("NormalizeKeyForFeed(%q) = %q, %v, want %q", input, got, err, want)
		}
	}
}

// Asserts no Shift was added. The exact output varies, since "Cmd" renders as
// "Super" off macOS.
func TestNormalizeKeyForFeed_ModifierNoShift(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"Cmd+A", "Ctrl+A", "Alt+A", "Primary+A"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			got, err := keyfeed.NormalizeKeyForFeed(input)
			if err != nil {
				t.Fatalf("NormalizeKeyForFeed(%q) error = %v, want nil", input, err)
			}

			if strings.Contains(got, "Shift") {
				t.Errorf(
					"NormalizeKeyForFeed(%q) = %q; Shift must not be injected when "+
						"the key already carries a modifier",
					input,
					got,
				)
			}

			if !strings.HasSuffix(got, "+A") {
				t.Errorf("NormalizeKeyForFeed(%q) = %q, want it to still end in +A", input, got)
			}
		})
	}
}
