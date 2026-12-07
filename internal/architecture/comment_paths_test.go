package architecture_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// bannerPattern matches a header comment naming the file's own path.
var bannerPattern = regexp.MustCompile(`^// ((?:internal|cmd)/[A-Za-z0-9_./-]+\.go)\s*$`)

// bannerScanLines is how far into a file a path header can appear, between
// the build tag and the package clause.
const bannerScanLines = 6

func TestCommentPaths_Headers(t *testing.T) {
	for _, file := range goFiles(t) {
		content, readErr := os.ReadFile(file.absPath)
		if readErr != nil {
			t.Fatalf("ReadFile(%s) error = %v", file.relPath, readErr)
		}

		lines := strings.Split(string(content), "\n")
		if len(lines) > bannerScanLines {
			lines = lines[:bannerScanLines]
		}

		for _, line := range lines {
			match := bannerPattern.FindStringSubmatch(line)
			if match == nil {
				continue
			}

			if match[1] == file.relPath {
				break
			}

			t.Errorf(
				"%s has a path header reading %q; either correct it or delete the "+
					"line, which only restates where the file already is",
				file.relPath,
				match[1],
			)

			break
		}
	}
}

// siblingRefPattern matches a comment pointing at another Go file by name,
// as in "see events.go" or "(see darwin/element.go".
var siblingRefPattern = regexp.MustCompile(`\bsee ([a-z][a-z0-9_]*(?:/[a-z][a-z0-9_]*)*\.go)\b`)

func TestCommentPaths_Siblings(t *testing.T) {
	internalPaths := internalFilePaths(t)

	for _, file := range goFiles(t) {
		content, readErr := os.ReadFile(file.absPath)
		if readErr != nil {
			t.Fatalf("ReadFile(%s) error = %v", file.relPath, readErr)
		}

		for line := range strings.SplitSeq(string(content), "\n") {
			if !strings.Contains(line, "//") {
				continue
			}

			for _, match := range siblingRefPattern.FindAllStringSubmatch(line, -1) {
				if resolvesUnderInternal(internalPaths, match[1]) {
					continue
				}

				t.Errorf(
					"%s points at %q, which does not exist under internal/; "+
						"update the reference or drop it",
					file.relPath,
					match[1],
				)
			}
		}
	}
}

// internalFilePaths returns the slash relative path of every file under
// internal/, walked once for the whole test.
func internalFilePaths(t *testing.T) []string {
	t.Helper()

	var found []string

	walkRepoFiles(t, findRepoRoot(t), func(file repoFile) {
		if strings.HasPrefix(file.rel, "internal/") {
			found = append(found, file.rel)
		}
	})

	assertWalkedAtLeast(t, "files under internal/", len(found), bulkWalkFloor)

	return found
}

// resolvesUnderInternal reports whether name is the tail of a path under
// internal/, on component boundaries. name may be a file name, a partial path
// ("darwin/element.go") or a repo path.
func resolvesUnderInternal(internalPaths []string, name string) bool {
	return slices.ContainsFunc(internalPaths, func(relPath string) bool {
		return relPath == name || strings.HasSuffix(relPath, "/"+name)
	})
}
