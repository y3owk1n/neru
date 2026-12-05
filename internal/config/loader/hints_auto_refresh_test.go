package loader_test

import "testing"

func TestLoadWithValidation_ReadsTheHintsAutoRefreshSection(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantEnabled bool
	}{
		{"defaults", "", false},
		{"switched on", "[hints.auto_refresh]\nenabled = true\n", true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := loadWithOverride(t, testCase.body, "")

			if got := result.Config.Hints.AutoRefresh.Enabled; got != testCase.wantEnabled {
				t.Fatalf("auto_refresh.enabled = %t, want %t", got, testCase.wantEnabled)
			}
		})
	}
}
