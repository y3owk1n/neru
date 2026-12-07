package architecture_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readNativeSource reads a repo-relative source file. A missing file fails
// loudly, so a rename can't turn a pin into a silent pass.
func readNativeSource(t *testing.T, repoRelPath string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(findRepoRoot(t), filepath.FromSlash(repoRelPath)))
	if err != nil {
		t.Fatalf("%s: cannot read native source (renamed?): %v", repoRelPath, err)
	}

	return string(content)
}

// pascalCase spells a config vocabulary value the way its Go constant's name
// ends, so "bottom" becomes "Bottom" and "top_left" becomes "TopLeft".
func pascalCase(value string) string {
	var built strings.Builder

	for word := range strings.SplitSeq(value, "_") {
		if word == "" {
			continue
		}

		built.WriteString(strings.ToUpper(word[:1]))
		built.WriteString(word[1:])
	}

	return built.String()
}
