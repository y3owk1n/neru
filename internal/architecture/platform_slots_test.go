package architecture_test

import (
	"go/build/constraint"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// These tests enforce the file layout rules in docs/contributing/porting.md
// ("File Layout Rules"), so a file's name says what it's for.
const (
	osDarwin  = "darwin"
	osLinux   = "linux"
	osWindows = "windows"
)

// knownOS lists the GOOS values the repo targets. "unix" is a build tag
// family and is handled as a named slot below.
var knownOS = []string{osDarwin, osLinux, osWindows}

// wholePlatformDirs are packages that are entirely one platform's code. Files
// there need no OS suffix but must still declare a build tag
// (TestPlatformPackageTags).
//
// The set is derived from the tree. A directory is in it if a path segment is
// an OS name, or if every file in it targets the same single OS (atspi, kwin).
func wholePlatformDirs(t *testing.T) map[string]string {
	t.Helper()

	whole := map[string]string{}

	// candidates maps a directory to the single OS its constrained files
	// target, or "" once a file disagrees.
	candidates := map[string]string{}

	for _, file := range goFiles(t) {
		if namedOS := dirOS(file.dir); namedOS != "" {
			whole[file.dir] = namedOS

			continue
		}

		if file.base == docGoFile {
			continue
		}

		constraints := parseConstraint(t, file.absPath)

		targetOS := ""
		if len(constraints.positiveOS) == 1 {
			targetOS = constraints.positiveOS[0]
		}

		seen, known := candidates[file.dir]
		switch {
		case !known:
			candidates[file.dir] = targetOS
		case seen != targetOS:
			// Mixed platforms, or a file with no single positive OS term.
			candidates[file.dir] = ""
		}
	}

	for dir, targetOS := range candidates {
		if targetOS != "" {
			whole[dir] = targetOS
		}
	}

	return whole
}

// dirOS returns the OS named by the deepest path segment equal to a known
// GOOS, or "". A subdirectory of linux/ is linux code.
func dirOS(dir string) string {
	for _, segment := range slices.Backward(strings.Split(dir, "/")) {
		if slices.Contains(knownOS, segment) {
			return segment
		}
	}

	return ""
}

// fallbackSuffixes are the only legal names for a file whose build constraint
// is a pure negation (no positive GOOS term).
//
//   - "_other.go"  the documented fallback slot
//   - "_unix.go"   the usual Go name for the !windows side of a split
var fallbackSuffixes = []string{"_other.go", "_unix.go"}

// bannedFallbackSuffixes are ad hoc spellings of "_other.go".
var bannedFallbackSuffixes = []string{
	"_stub.go",
	"_stubs.go",
	"_default.go",
	"_fallback.go",
	"_noop.go",
	"_generic.go",
	"_unsupported.go",
}

// fileConstraint holds what a file's build tag says about where it compiles.
type fileConstraint struct {
	// positiveOS are GOOS terms the file requires (e.g. "linux" for
	// `linux && cgo`). A file with more than one is exempt from the suffix rule.
	positiveOS []string
	// negatedOS are GOOS terms the file excludes (e.g. "darwin" for `!darwin`).
	negatedOS []string
	// requiresCgo / excludesCgo record the cgo polarity, if any.
	requiresCgo bool
	excludesCgo bool
	// hasConstraint is false for files with no //go:build line at all.
	hasConstraint bool
}

func TestPlatformFileSlots(t *testing.T) {
	whole := wholePlatformDirs(t)

	for _, file := range goFiles(t) {
		constraints := parseConstraint(t, file.absPath)
		if !constraints.hasConstraint {
			continue
		}

		checkBannedFallbackName(t, file)
		checkOSSuffixMatchesConstraint(t, file, constraints, whole)
		checkFallbackName(t, file, constraints)
		checkCgoSuffix(t, file, constraints)
	}
}

// checkBannedFallbackName rejects the ad hoc spellings of the fallback slot.
func checkBannedFallbackName(t *testing.T, file goFile) {
	t.Helper()

	for _, banned := range bannedFallbackSuffixes {
		if strings.HasSuffix(file.base, banned) {
			t.Errorf(
				"%s: platform files must not use the %q suffix; the fallback "+
					"slot is %q (docs/contributing/porting.md, File Layout Rules)",
				file.relPath,
				banned,
				"_other.go",
			)
		}
	}
}

// checkOSSuffixMatchesConstraint catches a file that compiles for exactly one
// OS but whose name doesn't say so, like a darwin-only tree.go.
func checkOSSuffixMatchesConstraint(
	t *testing.T,
	file goFile,
	constraints fileConstraint,
	whole map[string]string,
) {
	t.Helper()

	if len(constraints.positiveOS) != 1 {
		// No positive OS term (handled by checkFallbackName), or several
		// (a multi-platform file like `darwin || linux`).
		return
	}

	if _, single := whole[file.dir]; single {
		return
	}

	targetOS := constraints.positiveOS[0]
	if hasNameToken(file.base, targetOS) {
		return
	}

	t.Errorf(
		"%s: build constraint restricts this file to %s, but the filename does "+
			"not contain a %q slot token; rename it to *_%s.go (or *_%s_<backend>.go)",
		file.relPath,
		targetOS,
		targetOS,
		targetOS,
		targetOS,
	)
}

// checkFallbackName requires a file with a pure negation constraint to use a
// fallback slot name.
func checkFallbackName(t *testing.T, file goFile, constraints fileConstraint) {
	t.Helper()

	if len(constraints.positiveOS) > 0 || len(constraints.negatedOS) == 0 {
		return
	}

	for _, suffix := range fallbackSuffixes {
		if strings.HasSuffix(file.base, suffix) {
			return
		}
	}

	t.Errorf(
		"%s: build constraint excludes %s without targeting a platform, so this "+
			"is a fallback slot; name it *_other.go",
		file.relPath,
		strings.Join(constraints.negatedOS, ", "),
	)
}

// checkCgoSuffix requires a cgo-gated file to say so in its name, so a plain
// name has one meaning everywhere.
func checkCgoSuffix(t *testing.T, file goFile, constraints fileConstraint) {
	t.Helper()

	switch {
	case constraints.requiresCgo && !hasNameToken(file.base, "cgo"):
		t.Errorf(
			"%s: build constraint requires cgo, but the filename does not say "+
				"so; rename it to *_cgo.go",
			file.relPath,
		)
	case constraints.excludesCgo && !strings.HasSuffix(file.base, "_nocgo.go"):
		t.Errorf(
			"%s: build constraint excludes cgo, but the filename does not say "+
				"so; rename it to *_nocgo.go",
			file.relPath,
		)
	}
}

// An untagged file in darwin/ could import the bridge on every build, since
// the One Rule test and depguard exempt that directory.
func TestPlatformPackageTags(t *testing.T) {
	whole := wholePlatformDirs(t)
	fileSet := token.NewFileSet()

	for _, file := range goFiles(t) {
		wantOS, single := whole[file.dir]
		if !single {
			continue
		}

		// doc.go may stay untagged so `go vet ./...` resolves the package on
		// other hosts. It must hold only the package comment.
		if file.base == docGoFile && !parseConstraint(t, file.absPath).hasConstraint {
			parsed, err := parser.ParseFile(fileSet, file.absPath, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("ParseFile(%s) error = %v", file.relPath, err)
			}

			if len(parsed.Imports) > 0 {
				t.Errorf(
					"%s: an untagged doc.go in %s must import nothing, it holds "+
						"only the package comment",
					file.relPath,
					file.dir,
				)
			}

			continue
		}

		constraints := parseConstraint(t, file.absPath)

		if !constraints.hasConstraint {
			t.Errorf(
				"%s: every file in %s must declare //go:build %s, the package "+
					"is single-platform and nothing else keeps it out of other builds",
				file.relPath,
				file.dir,
				wantOS,
			)

			continue
		}

		if len(constraints.positiveOS) != 1 || constraints.positiveOS[0] != wantOS {
			t.Errorf(
				"%s: file in %s must be constrained to %s, got %v",
				file.relPath,
				file.dir,
				wantOS,
				constraints.positiveOS,
			)
		}
	}
}

type goFile struct {
	absPath string
	relPath string
	dir     string
	base    string
}

// goFiles returns every non-test Go file in the repo. Test files use the
// *_integration_<os>_test.go convention, which the suffix rules would misread.
func goFiles(t *testing.T) []goFile {
	t.Helper()

	repoRoot := findRepoRoot(t)

	var files []goFile

	walkRepoFiles(t, repoRoot, func(file repoFile) {
		if filepath.Ext(file.name) != goExt || strings.HasSuffix(file.name, "_test.go") {
			return
		}

		files = append(files, goFile{
			absPath: file.abs,
			relPath: file.rel,
			dir:     file.dir,
			base:    file.name,
		})
	})

	assertWalkedAtLeast(t, "non-test Go files", len(files), bulkWalkFloor)

	return files
}

// parseConstraint reads a file's //go:build line and summarizes which GOOS and
// cgo terms it requires or excludes.
func parseConstraint(t *testing.T, path string) fileConstraint {
	t.Helper()

	fileSet := token.NewFileSet()

	parsed, err := parser.ParseFile(
		fileSet,
		path,
		nil,
		parser.PackageClauseOnly|parser.ParseComments,
	)
	if err != nil {
		t.Fatalf("ParseFile(%s) error = %v", path, err)
	}

	var summary fileConstraint

	for _, group := range parsed.Comments {
		for _, comment := range group.List {
			if !constraint.IsGoBuild(comment.Text) {
				continue
			}

			expr, parseErr := constraint.Parse(comment.Text)
			if parseErr != nil {
				t.Fatalf("constraint.Parse(%s) error = %v", path, parseErr)
			}

			summary.hasConstraint = true
			collectTerms(expr, false, &summary)
		}
	}

	return summary
}

// collectTerms walks a build expression, recording each tag with the polarity
// it appears under. Negation flips as it descends through NotExpr.
func collectTerms(expr constraint.Expr, negated bool, summary *fileConstraint) {
	switch node := expr.(type) {
	case *constraint.TagExpr:
		recordTag(node.Tag, negated, summary)
	case *constraint.NotExpr:
		collectTerms(node.X, !negated, summary)
	case *constraint.AndExpr:
		collectTerms(node.X, negated, summary)
		collectTerms(node.Y, negated, summary)
	case *constraint.OrExpr:
		collectTerms(node.X, negated, summary)
		collectTerms(node.Y, negated, summary)
	}
}

func recordTag(tag string, negated bool, summary *fileConstraint) {
	if tag == "cgo" {
		if negated {
			summary.excludesCgo = true
		} else {
			summary.requiresCgo = true
		}

		return
	}

	for _, osName := range knownOS {
		if tag != osName {
			continue
		}

		if negated {
			summary.negatedOS = appendUnique(summary.negatedOS, tag)
		} else {
			summary.positiveOS = appendUnique(summary.positiveOS, tag)
		}

		return
	}
}

func appendUnique(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}

	return append(values, value)
}

// hasNameToken reports whether the filename contains token as a whole
// segment between underscores. "linuxish.go" doesn't match "linux".
func hasNameToken(base, token string) bool {
	name := strings.TrimSuffix(base, ".go")

	return slices.Contains(strings.Split(name, "_"), token)
}

func TestPackageCommentsReachable(t *testing.T) {
	type pkgInfo struct {
		hasUntaggedFile    bool
		commentFiles       []string
		untaggedCommentFor bool
	}

	packages := make(map[string]*pkgInfo)

	for _, file := range goFiles(t) {
		info, ok := packages[file.dir]
		if !ok {
			info = &pkgInfo{}
			packages[file.dir] = info
		}

		tagged := parseConstraint(t, file.absPath).hasConstraint
		if !tagged {
			info.hasUntaggedFile = true
		}

		if !hasPackageComment(t, file.absPath) {
			continue
		}

		info.commentFiles = append(info.commentFiles, file.base)

		if !tagged {
			info.untaggedCommentFor = true
		}
	}

	for dir, info := range packages {
		if len(info.commentFiles) == 0 || !info.hasUntaggedFile || info.untaggedCommentFor {
			continue
		}

		t.Errorf(
			"%s: the package comment is only in build-tagged file(s) %v, so targets "+
				"excluded by those tags have no package documentation; move it to an "+
				"untagged doc.go",
			dir,
			info.commentFiles,
		)
	}
}

// godoclint only sees the host platform.
func TestOnePackageComment(t *testing.T) {
	commentFiles := make(map[string][]string)

	for _, file := range goFiles(t) {
		if hasPackageComment(t, file.absPath) {
			commentFiles[file.dir] = append(commentFiles[file.dir], file.base)
		}
	}

	for dir, files := range commentFiles {
		if len(files) > 1 {
			slices.Sort(files)
			t.Errorf(
				"%s: %d files carry a package comment (%v); exactly one should — "+
					"keep it in doc.go and demote the others to file comments by "+
					"leaving a blank line before the package clause",
				dir,
				len(files),
				files,
			)
		}
	}
}

// hasPackageComment reports whether a file has a package comment, meaning a
// comment group right before the package clause that holds more than tool
// directives.
func hasPackageComment(t *testing.T, path string) bool {
	t.Helper()

	fileSet := token.NewFileSet()

	parsed, err := parser.ParseFile(
		fileSet,
		path,
		nil,
		parser.PackageClauseOnly|parser.ParseComments,
	)
	if err != nil {
		t.Fatalf("ParseFile(%s) error = %v", path, err)
	}

	if parsed.Doc == nil {
		return false
	}

	// A group of only tool directives documents nothing. File-wide lint
	// exemptions attach to the package clause.
	for _, comment := range parsed.Doc.List {
		text := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//"))
		if !strings.HasPrefix(text, "nolint:") && !strings.HasPrefix(text, "go:") {
			return true
		}
	}

	return false
}
