package architecture_test

import (
	"go/ast"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// bulkWalkFloor is the floor for a guardrail over a whole class of file (all
// Go files, all contributor docs). The checkout has hundreds of each.
const bulkWalkFloor = 10

// keptGoFile is the source file the fixture trees below expect a walk to reach.
const keptGoFile = "internal/domain/keep.go"

// skippedWalkDirNames are directory names that walks in this package skip
// (version control, build outputs, the golangci-lint cache, vendored code).
// golangci-lint trims its cache while running, so a walk there can hit a
// deleted file.
var skippedWalkDirNames = map[string]bool{
	".git": true, ".golangci-cache": true, "bin": true, "build": true,
	"node_modules": true, "vendor": true,
}

// agentWorktreeDir is where agent tooling puts its checkouts, relative to the
// repository root. Everything below it is another checkout.
var agentWorktreeDir = filepath.Join(".claude", "worktrees")

// isSkippedWalkDir reports whether the directory at dirPath should be pruned
// from a walk over the checkout rooted at repoRoot. Beyond the skipped names,
// it prunes other checkouts: agentWorktreeDir and any directory below the root
// with its own .git entry.
func isSkippedWalkDir(repoRoot, dirPath string) bool {
	// Never prune the root. It has a .git too and may sit in a directory
	// with a skipped name, like ~/build.
	if filepath.Clean(dirPath) == filepath.Clean(repoRoot) {
		return false
	}

	if skippedWalkDirNames[filepath.Base(dirPath)] {
		return true
	}

	if filepath.Clean(dirPath) == filepath.Join(repoRoot, agentWorktreeDir) {
		return true
	}

	_, statErr := os.Lstat(filepath.Join(dirPath, ".git"))

	return statErr == nil
}

// findRepoRoot locates the checkout this test binary was built from, whatever
// the working directory.
func findRepoRoot(t *testing.T) string {
	t.Helper()

	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller(0) failed")
	}

	return filepath.Dir(filepath.Dir(filepath.Dir(currentFile)))
}

// repoFile is one file a repository walk reached.
type repoFile struct {
	// abs is the absolute path, for opening and parsing the file.
	abs string
	// rel is the slash-separated path relative to the repository root, as
	// failure messages print it.
	rel string
	// dir is rel's directory, slash-separated.
	dir string
	// name is the base name.
	name string
}

// walkRepoFiles calls visit for each file of the checkout at repoRoot, pruned
// by isSkippedWalkDir. It's the one walk in this package. Each caller filters
// to its subject and asserts a floor with assertWalkedAtLeast.
func walkRepoFiles(t *testing.T, repoRoot string, visit func(file repoFile)) {
	t.Helper()

	ignored := ignoredRepoFiles(t, repoRoot)

	walkErr := filepath.WalkDir(
		repoRoot,
		func(entryPath string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if entry.IsDir() {
				if isSkippedWalkDir(repoRoot, entryPath) {
					return filepath.SkipDir
				}

				return nil
			}

			relPath, relErr := filepath.Rel(repoRoot, entryPath)
			if relErr != nil {
				return relErr
			}

			slashed := filepath.ToSlash(relPath)
			if ignored[slashed] {
				return nil
			}

			visit(repoFile{
				abs:  entryPath,
				rel:  slashed,
				dir:  path.Dir(slashed),
				name: entry.Name(),
			})

			return nil
		},
	)
	if walkErr != nil {
		t.Fatalf("walking the checkout at %s: %v", repoRoot, walkErr)
	}
}

// ignoredRepoFiles lists the files git ignores in the checkout, relative to
// repoRoot and slash-separated. Guardrails skip them.
func ignoredRepoFiles(t *testing.T, repoRoot string) map[string]bool {
	t.Helper()

	ignored := map[string]bool{}

	// A root that is not a checkout (the fixtures the walk's own tests build
	// in a temp dir) ignores nothing.
	out, err := exec.CommandContext(
		t.Context(),
		"git", "-C", repoRoot, "ls-files", "-z", "--others", "--ignored", "--exclude-standard",
	).Output()
	if err != nil {
		return ignored
	}

	for rel := range strings.SplitSeq(string(out), "\x00") {
		if rel != "" {
			ignored[filepath.ToSlash(rel)] = true
		}
	}

	return ignored
}

// assertWalkedAtLeast fails the test when a guardrail saw fewer than floor
// files. Floors sit far below a healthy count, so only a broken walk trips
// them.
func assertWalkedAtLeast(t *testing.T, subject string, found, floor int) {
	t.Helper()

	if found >= floor {
		return
	}

	t.Errorf(
		"the walk reached %d %s, want at least %d; the walk is broken and this "+
			"check would pass vacuously",
		found, subject, floor,
	)
}

// .claude stays walked for TestClaudeGuideSymlink and
// TestAgentSkillsCanonical.
func TestRepoWalk_SkipsCheckouts(t *testing.T) {
	root := t.TempDir()

	// The root has its own .git and is still walked.
	writeWalkFile(t, root, ".git/config")

	writeWalkFile(t, root, keptGoFile)
	writeWalkFile(t, root, ".claude/skills/neru-create-pr/SKILL.md")

	// A first-party directory that happens to be called worktrees.
	writeWalkFile(t, root, "worktrees/keep.go")

	// An agent worktree: git leaves a .git file pointing at the real git dir.
	writeWalkFile(t, root, ".claude/worktrees/agent-a/.git")
	writeWalkFile(t, root, ".claude/worktrees/agent-a/internal/domain/keep.go")

	// A nested clone, where .git is a directory instead.
	writeWalkFile(t, root, ".claude/worktrees/agent-b/.git/config")
	writeWalkFile(t, root, ".claude/worktrees/agent-b/cmd/neru/main.go")

	// A leftover with no .git, such as an interrupted removal. Still another
	// checkout's source.
	writeWalkFile(t, root, ".claude/worktrees/agent-c/internal/domain/keep.go")

	// A nested checkout parked outside .claude.
	writeWalkFile(t, root, "tmp/scratch-checkout/.git")
	writeWalkFile(t, root, "tmp/scratch-checkout/internal/domain/keep.go")
	writeWalkFile(t, root, "tmp/keep.go")

	// Skipped names.
	writeWalkFile(t, root, "vendor/dep/keep.go")
	writeWalkFile(t, root, "node_modules/dep/index.js")

	// The golangci-lint cache.
	writeWalkFile(t, root, ".golangci-cache/00/00deadbeef-a")

	want := []string{
		".claude/skills/neru-create-pr/SKILL.md",
		keptGoFile,
		"tmp/keep.go",
		"worktrees/keep.go",
	}

	got := walkedFiles(t, root)

	if !slices.Equal(got, want) {
		t.Errorf("walk visited\n\t%s\nwant\n\t%s",
			strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
	}
}

// A root judged by its name or its .git would be pruned, and the guardrails
// would check nothing.
func TestRepoWalk_RootNamedLikeSkipped(t *testing.T) {
	root := filepath.Join(t.TempDir(), "build")

	writeWalkFile(t, root, ".git/config")
	writeWalkFile(t, root, keptGoFile)

	want := []string{keptGoFile}

	got := walkedFiles(t, root)

	if !slices.Equal(got, want) {
		t.Errorf("walk visited %v, want %v", got, want)
	}
}

func TestRepoWalk_DescribesFiles(t *testing.T) {
	root := t.TempDir()

	writeWalkFile(t, root, keptGoFile)

	var seen []repoFile

	walkRepoFiles(t, root, func(file repoFile) {
		seen = append(seen, file)
	})

	assertWalkedAtLeast(t, "files in the fixture tree", len(seen), 1)

	if len(seen) != 1 {
		t.Fatalf("walk visited %d files, want 1", len(seen))
	}

	want := repoFile{
		abs:  filepath.Join(root, "internal", "domain", "keep.go"),
		rel:  keptGoFile,
		dir:  "internal/domain",
		name: "keep.go",
	}

	if seen[0] != want {
		t.Errorf("walk reported %+v, want %+v", seen[0], want)
	}
}

func TestRepoWalk_AssertsFloor(t *testing.T) {
	walkers := 0

	forEachTestFile(t, func(source repoFile, _ *token.FileSet, file *ast.File) {
		if source.dir != architecturePackageDir {
			return
		}

		for _, decl := range file.Decls {
			funcDecl, isFunc := decl.(*ast.FuncDecl)
			if !isFunc || funcDecl.Body == nil {
				continue
			}

			if !callsAnyMethod(funcDecl.Body, []string{"walkRepoFiles"}) {
				continue
			}

			walkers++

			if callsAnyMethod(funcDecl.Body, []string{"assertWalkedAtLeast"}) {
				continue
			}

			t.Errorf(
				"%s: %s walks the checkout without asserting a floor on what it "+
					"found; call assertWalkedAtLeast, or the guardrail behind it "+
					"passes green over an empty walk",
				source.rel, funcDecl.Name.Name,
			)
		}
	})

	assertWalkedAtLeast(t, "functions calling the walker", walkers, walkingFunctionFloor)
}

// walkingFunctionFloor is the fewest functions expected to call the walker
// (ten today).
const walkingFunctionFloor = 5

// architecturePackageDir is where this package's own files live, as the walker
// spells a directory.
const architecturePackageDir = "internal/architecture"

// walkedFiles walks root through the shared walker and returns the
// slash-relative paths it reached, sorted.
func walkedFiles(t *testing.T, root string) []string {
	t.Helper()

	var found []string

	walkRepoFiles(t, root, func(file repoFile) {
		found = append(found, file.rel)
	})

	// Every fixture leaves something to reach. Reaching nothing means the tree
	// was never written.
	assertWalkedAtLeast(t, "files in the fixture tree", len(found), 1)

	slices.Sort(found)

	return found
}

// writeWalkFile creates an empty file at relPath under root, parents included.
func writeWalkFile(t *testing.T, root, relPath string) {
	t.Helper()

	filePath := filepath.Join(root, filepath.FromSlash(relPath))

	mkdirErr := os.MkdirAll(filepath.Dir(filePath), 0o750)
	if mkdirErr != nil {
		t.Fatalf("MkdirAll(%s) error = %v", filepath.Dir(filePath), mkdirErr)
	}

	writeErr := os.WriteFile(filePath, nil, 0o600)
	if writeErr != nil {
		t.Fatalf("WriteFile(%s) error = %v", filePath, writeErr)
	}
}
