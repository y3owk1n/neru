package architecture_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// docsExemptFromLinkChecking are docs allowed to name paths that don't exist.
// Keep it empty. An entry should be temporary and carry its reason.
var docsExemptFromLinkChecking = map[string]string{}

// repoPathPattern matches a markdown link target or inline code path starting
// at a top level repo directory. Prose like "the app/modes handler" doesn't
// match.
var repoPathPattern = regexp.MustCompile(
	`(?:\]\(|` + "`" + `)((?:\.\./)*(?:internal|cmd|configs|scripts|resources|assets|protocol|nix)/[A-Za-z0-9_./-]+)`,
)

func TestDocLinks_MissingPaths(t *testing.T) {
	repoRoot := findRepoRoot(t)

	for _, doc := range markdownFiles(t, repoRoot) {
		if _, exempt := docsExemptFromLinkChecking[doc.relPath]; exempt {
			continue
		}

		for _, reference := range missingRepoPaths(t, repoRoot, doc) {
			t.Errorf(
				"%s references %q, which does not exist; update the link or the "+
					"path (each fact has one home, see docs/contributing/porting.md, "+
					"Documentation Checklist)",
				doc.relPath,
				reference,
			)
		}
	}
}

// missingRepoPaths returns the repo paths a doc names that resolve to nothing.
func missingRepoPaths(t *testing.T, repoRoot string, doc markdownFile) []string {
	t.Helper()

	content, readErr := os.ReadFile(doc.absPath)
	if readErr != nil {
		t.Fatalf("ReadFile(%s) error = %v", doc.relPath, readErr)
	}

	var missing []string

	for _, match := range repoPathPattern.FindAllStringSubmatch(string(content), -1) {
		reference := match[1]

		// Links are relative to the doc, inline code to the repo root. Try
		// both.
		resolved := filepath.Join(
			repoRoot,
			filepath.Dir(doc.relPath),
			filepath.FromSlash(reference),
		)

		_, relErr := os.Stat(resolved)
		if relErr == nil {
			continue
		}

		_, rootErr := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(reference)))
		if rootErr == nil {
			continue
		}

		missing = append(missing, reference)
	}

	return missing
}

func TestDocLinks_Exemptions(t *testing.T) {
	repoRoot := findRepoRoot(t)

	for relPath, reason := range docsExemptFromLinkChecking {
		absPath := filepath.Join(repoRoot, filepath.FromSlash(relPath))

		_, statErr := os.Stat(absPath)
		if statErr != nil {
			t.Errorf(
				"exempt doc %s no longer exists (%q); delete its entry",
				relPath,
				reason,
			)

			continue
		}

		doc := markdownFile{relPath: relPath, absPath: absPath}
		if len(missingRepoPaths(t, repoRoot, doc)) == 0 {
			t.Errorf(
				"exempt doc %s no longer names a missing path (%q); delete its entry",
				relPath,
				reason,
			)
		}
	}
}

type markdownFile struct {
	relPath string
	absPath string
}

// markdownFiles returns the root guides and everything under docs/.
func markdownFiles(t *testing.T, repoRoot string) []markdownFile {
	t.Helper()

	var found []markdownFile

	walkRepoFiles(t, repoRoot, func(file repoFile) {
		if !strings.HasSuffix(file.rel, ".md") || !isContributorDoc(file.rel) {
			return
		}

		found = append(found, markdownFile{relPath: file.rel, absPath: file.abs})
	})

	assertWalkedAtLeast(t, "contributor documents", len(found), bulkWalkFloor)

	return found
}

// isContributorDoc reports whether a repo relative path is a root guide or
// under docs/.
func isContributorDoc(relPath string) bool {
	return !strings.Contains(relPath, "/") || strings.HasPrefix(relPath, "docs/")
}
