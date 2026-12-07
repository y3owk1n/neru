package architecture_test

import (
	"fmt"
	"go/build"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// foundationRecipe is the just recipe running the cross platform foundation
// slice (docs/contributing/development.md). The slice is computed here, and
// `just list-foundation-packages` prints it.
const foundationRecipe = "test-foundation"

// ciWorkflow is what CI runs. It calls individual recipes, not `ci`, so both
// are checked.
const ciWorkflow = ".github/workflows/ci.yml"

// localCIRecipe is the gate to run before pushing, per CONTRIBUTING.md and
// AGENTS.md. It must run everything ciWorkflow runs.
const localCIRecipe = "ci"

// listFoundationEnv makes the test print the computed slice, one package per
// line, for `just list-foundation-packages`.
const listFoundationEnv = "NERU_LIST_FOUNDATION"

// foundationGOARCH stays fixed while GOOS varies, so a package split by
// *_arm64.go doesn't read as platform dependent.
const foundationGOARCH = "amd64"

// minFoundationPackages is the fewest packages the slice may hold before the
// walk counts as broken.
const minFoundationPackages = 25

// foundationExemptions are packages the slice runs despite platform tagged
// source, mapped to why. TestFoundationExemptions checks each one,
// so the list can only shrink.
var foundationExemptions = map[string]string{
	"./internal/config": "its four platform files hold applyPlatformDefaults and " +
		"nothing else; the schema, the validators and the loader they gate are " +
		"shared, and they are what Linux and Windows work breaks",
}

func TestFoundationSliceRecipe(t *testing.T) {
	want := foundationSlice(t)

	if os.Getenv(listFoundationEnv) != "" {
		for _, pkg := range want {
			// This print is the output of `just list-foundation-packages`.
			//nolint:forbidigo
			fmt.Println(pkg)
		}
	}

	if len(want) < minFoundationPackages {
		t.Fatalf(
			"found %d foundation packages, expected at least %d; the walk or the "+
				"build-constraint match is broken, not the recipe",
			len(want),
			minFoundationPackages,
		)
	}

	got := recipePackages(t, parseJustfile(t))

	for _, pkg := range want {
		if !slices.Contains(got, pkg) {
			t.Errorf(
				"%s compiles to the same files on %s and has tests, but the %s "+
					"recipe in %s does not run it",
				pkg,
				strings.Join(knownOS, ", "),
				foundationRecipe,
				justfileName,
			)
		}
	}

	for _, pkg := range got {
		if slices.Contains(want, pkg) {
			continue
		}

		t.Errorf(
			"the %s recipe in %s runs %s, which does not compile to the same "+
				"files on %s; drop it, or add it to foundationExemptions with a reason",
			foundationRecipe,
			justfileName,
			pkg,
			strings.Join(knownOS, ", "),
		)
	}

	if t.Failed() {
		t.Logf(
			"the %s recipe should run exactly these packages "+
				"(`just list-foundation-packages` prints them):\n%s",
			foundationRecipe,
			strings.Join(want, "\n"),
		)
	}
}

func TestFoundationSliceInCI(t *testing.T) {
	recipes := parseJustfile(t)

	// Fail clearly if the recipe was renamed or deleted.
	recipes.mustFind(t, foundationRecipe)

	roots := workflowRecipes(t, recipes)
	if len(roots) == 0 {
		t.Fatalf(
			"%s runs no recipe %s defines; the invocation match is broken, not CI",
			ciWorkflow,
			justfileName,
		)
	}

	if !recipes.reaches(roots, foundationRecipe) {
		t.Errorf(
			"%s runs %s, and none of them reaches %s; CI does not gate on the "+
				"recipe contributors are told to trust",
			ciWorkflow,
			strings.Join(roots, ", "),
			foundationRecipe,
		)
	}

	if !recipes.reaches([]string{localCIRecipe}, foundationRecipe) {
		t.Errorf(
			"the %s recipe in %s does not reach %s, so it is no longer the "+
				"host-local run of the same recipes that CONTRIBUTING.md says it is",
			localCIRecipe,
			justfileName,
			foundationRecipe,
		)
	}
}

func TestFoundationExemptions(t *testing.T) {
	byPath := map[string]packageDir{}
	for _, dir := range goPackageDirs(t) {
		byPath[dir.rel] = dir
	}

	for pkg, reason := range foundationExemptions {
		if reason == "" {
			t.Errorf("%s is exempt with no reason given", pkg)
		}

		dir, found := byPath[pkg]
		if !found {
			t.Errorf("%s is exempt but no such package exists; drop the entry", pkg)

			continue
		}

		if isFoundationPackage(t, dir) {
			t.Errorf(
				"%s no longer carries platform-tagged source, so it needs no "+
					"exemption; drop the entry and let it be derived",
				pkg,
			)
		}

		for _, goos := range knownOS {
			built := buildableFiles(t, dir, goos)
			if len(built.source) == 0 || len(built.tests) == 0 {
				t.Errorf(
					"%s is exempt from the foundation slice, but on %s it has %d "+
						"source and %d test files; the slice cannot claim to run it "+
						"everywhere",
					pkg,
					goos,
					len(built.source),
					len(built.tests),
				)
			}
		}
	}
}

// foundationSlice returns, sorted, the exemptions plus each package with tests
// that compiles to the same files on every target.
func foundationSlice(t *testing.T) []string {
	t.Helper()

	var slice []string

	for _, dir := range goPackageDirs(t) {
		if isFoundationPackage(t, dir) {
			slice = append(slice, dir.rel)
		}
	}

	for pkg := range foundationExemptions {
		slice = append(slice, pkg)
	}

	slices.Sort(slice)

	return slices.Compact(slice)
}

// isFoundationPackage reports whether a package has tests and compiles to the
// same files on every target. Comparing files catches //go:build lines that
// file names don't show.
func isFoundationPackage(t *testing.T, dir packageDir) bool {
	t.Helper()

	reference := buildableFiles(t, dir, knownOS[0])
	if len(reference.source) == 0 || len(reference.tests) == 0 {
		return false
	}

	for _, goos := range knownOS[1:] {
		built := buildableFiles(t, dir, goos)
		if !slices.Equal(built.source, reference.source) ||
			!slices.Equal(built.tests, reference.tests) {
			return false
		}
	}

	return true
}

// buildSet is the sorted result of asking the toolchain which of a package's
// files compile for one target.
type buildSet struct {
	source []string
	tests  []string
}

// buildableFiles asks go/build which files in dir compile for goos. Cgo is on
// so cgo files count on the target that has them.
func buildableFiles(t *testing.T, dir packageDir, goos string) buildSet {
	t.Helper()

	context := build.Default
	context.GOOS = goos
	context.GOARCH = foundationGOARCH
	context.CgoEnabled = true

	var built buildSet

	for _, name := range dir.files {
		matched, err := context.MatchFile(dir.abs, name)
		if err != nil {
			t.Fatalf("MatchFile(%s, %s) for %s error = %v", dir.rel, name, goos, err)
		}

		if !matched {
			continue
		}

		if strings.HasSuffix(name, "_test.go") {
			built.tests = append(built.tests, name)
		} else {
			built.source = append(built.source, name)
		}
	}

	slices.Sort(built.source)
	slices.Sort(built.tests)

	return built
}

// packageDir is one directory of Go source, named the way the recipe names it.
type packageDir struct {
	// rel is the import path as `go test` takes it, e.g. "./internal/domain/hint".
	rel   string
	abs   string
	files []string
}

// goPackageDirs returns every directory in the repo holding Go source, test
// files included.
func goPackageDirs(t *testing.T) []packageDir {
	t.Helper()

	repoRoot := findRepoRoot(t)
	byDir := map[string][]string{}

	walkRepoFiles(t, repoRoot, func(file repoFile) {
		if filepath.Ext(file.name) != goExt {
			return
		}

		byDir[file.dir] = append(byDir[file.dir], file.name)
	})

	assertWalkedAtLeast(t, "directories of Go source", len(byDir), bulkWalkFloor)

	dirs := make([]packageDir, 0, len(byDir))

	for relDir, files := range byDir {
		dirs = append(dirs, packageDir{
			rel:   "./" + relDir,
			abs:   filepath.Join(repoRoot, filepath.FromSlash(relDir)),
			files: files,
		})
	}

	slices.SortFunc(dirs, func(a, b packageDir) int { return strings.Compare(a.rel, b.rel) })

	return dirs
}

// recipePackagePattern matches the package arguments in a just recipe. The
// recipe's echo lines carry no "./" token, so nothing else in the body matches.
var recipePackagePattern = regexp.MustCompile(`\./[A-Za-z0-9._/-]+`)

// recipePackages returns the packages the test-foundation recipe passes to
// `go test`, sorted, failing on a package listed twice.
func recipePackages(t *testing.T, recipes justRecipes) []string {
	t.Helper()

	listed := recipePackagePattern.FindAllString(recipes.mustFind(t, foundationRecipe).body, -1)
	slices.Sort(listed)

	deduped := slices.Compact(slices.Clone(listed))
	if len(deduped) != len(listed) {
		t.Errorf(
			"the %s recipe in %s lists a package more than once",
			foundationRecipe,
			justfileName,
		)
	}

	return deduped
}

// workflowRecipes returns the recipes the CI workflow executes, sorted.
func workflowRecipes(t *testing.T, recipes justRecipes) []string {
	t.Helper()

	invoked := recipes.invokedIn(withoutComments(workflowRunCommands(t)))
	slices.Sort(invoked)

	return slices.Compact(invoked)
}

// runKeyPattern matches a step's `run:` key, capturing its indentation and the
// rest of the line (empty for a block scalar).
var runKeyPattern = regexp.MustCompile(`^(\s*)(?:-\s+)?run:\s*(.*)$`)

// workflowRunCommands returns every `run:` value in the CI workflow, inline or
// block scalar. Step names like `- name: Run just test-ci` are skipped, since
// they'd outlive a deleted run line.
func workflowRunCommands(t *testing.T) string {
	t.Helper()

	var (
		commands       []string
		blockKeyIndent int
		inBlock        bool
	)

	for line := range strings.Lines(readRepoFile(t, ciWorkflow)) {
		line = strings.TrimRight(line, "\n")

		if inBlock {
			indent := len(line) - len(strings.TrimLeft(line, " "))
			if strings.TrimSpace(line) == "" || indent > blockKeyIndent {
				commands = append(commands, line)

				continue
			}

			inBlock = false
		}

		match := runKeyPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}

		// `run: |` and `run: >` carry the command on the lines below, indented
		// past the key. Anything else is the command itself.
		if strings.HasPrefix(match[2], "|") || strings.HasPrefix(match[2], ">") {
			blockKeyIndent = len(match[1])
			inBlock = true

			continue
		}

		commands = append(commands, match[2])
	}

	if len(commands) == 0 {
		t.Fatalf("%s runs no steps; the run: match is broken, not CI", ciWorkflow)
	}

	return strings.Join(commands, "\n")
}

// withoutComments drops whole line # comments from the justfile or workflow
// shell, so a comment naming a recipe doesn't count as running it.
func withoutComments(text string) string {
	var kept []string

	for line := range strings.Lines(text) {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			kept = append(kept, line)
		}
	}

	return strings.Join(kept, "")
}

// readRepoFile returns the contents of a path relative to the repo root.
func readRepoFile(t *testing.T, rel string) string {
	t.Helper()

	path := filepath.Join(findRepoRoot(t), filepath.FromSlash(rel))

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}

	return string(data)
}
