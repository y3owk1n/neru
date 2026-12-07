package architecture_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// See AGENTS.md "Agent Resources".
func TestClaudeGuideSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows checkouts may materialize symlinks as plain files")
	}

	repoRoot := findRepoRoot(t)
	found := 0

	walkRepoFiles(t, repoRoot, func(file repoFile) {
		if file.name != "AGENTS.md" {
			return
		}

		found++

		assertSymlinkTarget(t, filepath.Join(filepath.Dir(file.abs), "CLAUDE.md"), "AGENTS.md")
	})

	// At least two. A walk that pruned everything still finds the root guide,
	// so a nested guide proves it descended.
	assertWalkedAtLeast(t, "AGENTS.md agent guides", found, 2)
}

func TestAgentSkillsCanonical(t *testing.T) {
	repoRoot := findRepoRoot(t)

	entries, err := os.ReadDir(filepath.Join(repoRoot, ".agents", "skills"))
	if err != nil {
		t.Fatalf("reading .agents/skills: %v", err)
	}

	if len(entries) == 0 {
		t.Fatal(".agents/skills is empty; the project skills are gone")
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			t.Errorf(
				".agents/skills/%s is not a directory; skill bodies are canonical here",
				entry.Name(),
			)

			continue
		}

		skillFile := filepath.Join(repoRoot, ".agents", "skills", entry.Name(), "SKILL.md")

		_, err := os.Stat(skillFile)
		if err != nil {
			t.Errorf(".agents/skills/%s is missing SKILL.md: %v", entry.Name(), err)
		}
	}

	if runtime.GOOS == "windows" {
		return
	}

	assertSymlinkTarget(
		t,
		filepath.Join(repoRoot, ".claude", "skills"),
		filepath.Join("..", ".agents", "skills"),
	)
}

// .claude/worktrees holds agent checkouts that `git add -A` would stage. The
// rest of .claude stays tracked.
func TestAgentWorktreesIgnored(t *testing.T) {
	repoRoot := findRepoRoot(t)

	content, err := os.ReadFile(filepath.Join(repoRoot, ".gitignore"))
	if err != nil {
		t.Fatalf("reading .gitignore: %v", err)
	}

	// The path the entry must name, from the walks' constant so they can't
	// drift, and its parent, which would also ignore tracked agent files.
	worktreesPattern := filepath.ToSlash(agentWorktreeDir)
	claudePattern := filepath.ToSlash(filepath.Dir(agentWorktreeDir))

	found := false

	for line := range strings.SplitSeq(string(content), "\n") {
		pattern := strings.TrimSpace(line)

		if pattern == "" || strings.HasPrefix(pattern, "#") {
			continue
		}

		// Trimming slashes folds ".claude/worktrees", "/.claude/worktrees/" and
		// the mixtures into one spelling. A negation ("!") survives the trim
		// and matches neither.
		switch strings.Trim(pattern, "/") {
		case worktreesPattern:
			found = true
		case claudePattern:
			t.Errorf(
				".gitignore ignores %q, which untracks the agent guide layout; "+
					"name worktrees beneath it instead",
				pattern,
			)
		}
	}

	if !found {
		t.Error(
			".gitignore does not ignore .claude/worktrees; agent checkouts parked " +
				"there show as untracked and `git add -A` stages them",
		)
	}
}

// assertSymlinkTarget fails the test unless path is a symlink pointing at
// exactly target.
func assertSymlinkTarget(t *testing.T, path, target string) {
	t.Helper()

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("%s missing: %v", path, err)
	}

	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("%s must be a symlink to %s, not a real file or directory", path, target)
	}

	got, err := os.Readlink(path)
	if err != nil {
		t.Fatalf("reading %s symlink: %v", path, err)
	}

	if got != target {
		t.Fatalf("%s points at %q, want %q", path, got, target)
	}
}
