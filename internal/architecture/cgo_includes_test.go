package architecture_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var relativeIncludePattern = regexp.MustCompile(`#include\s+"(\.\.?/[^"]+)"`)

// goExt is the Go source extension. Three files here use it, and goconst
// counts the literal.
const goExt = ".go"

// cgoSourceExtensions are the files a relative #include can appear in.
var cgoSourceExtensions = map[string]bool{
	goExt: true,
	".h":  true,
	".m":  true,
	".c":  true,
}

// cgoSourceRoots are the trees whose includes are checked. .devbox is left
// out (its vendored Rust toolchain has C headers with includes we don't own).
var cgoSourceRoots = []string{"internal/", "cmd/"}

// bridgePackageDirPrefix is where bridges live (internal/adapter/platform/<os>/).
// A relative #include that resolves below it is a bridge header, and its
// directory is the bridge package.
const bridgePackageDirPrefix = "internal/adapter/platform/"

// nativeCgoFloor is the fewest .h/.m/.c files the native bridges hold. The
// full set is mostly Go, so its floor says nothing about the native files.
const nativeCgoFloor = 10

// isCgoSource reports whether a walked file can hold a relative #include and
// sits under one of cgoSourceRoots.
func isCgoSource(file repoFile) bool {
	if !cgoSourceExtensions[filepath.Ext(file.name)] {
		return false
	}

	for _, root := range cgoSourceRoots {
		if strings.HasPrefix(file.rel, root) {
			return true
		}
	}

	return false
}

// isNativeSource reports whether a walked file is C or Objective-C.
func isNativeSource(file repoFile) bool {
	return filepath.Ext(file.name) != goExt
}

// A broken relative #include only fails a cgo build on the target OS. `go vet`
// misses it (CGO_ENABLED=0 skips the file).
func TestCgoIncludes_Relative(t *testing.T) {
	repoRoot := findRepoRoot(t)
	checked := 0
	native := 0

	walkRepoFiles(t, repoRoot, func(file repoFile) {
		if !isCgoSource(file) {
			return
		}

		checked++

		if isNativeSource(file) {
			native++
		}

		content, readErr := os.ReadFile(file.abs)
		if readErr != nil {
			t.Fatalf("ReadFile(%s) error = %v", file.rel, readErr)
		}

		for _, match := range relativeIncludePattern.FindAllStringSubmatch(string(content), -1) {
			include := match[1]

			target := filepath.Join(filepath.Dir(file.abs), filepath.FromSlash(include))

			_, statErr := os.Stat(target)
			if statErr == nil {
				continue
			}

			t.Errorf(
				"%s includes %q, which does not resolve; a relative include "+
					"breaks when its package moves a directory deeper, and only "+
					"a cgo build for that platform would otherwise catch it",
				file.rel,
				include,
			)
		}
	})

	assertWalkedAtLeast(t, "sources that could carry a relative include", checked, bulkWalkFloor)
	assertWalkedAtLeast(t, "native sources among them", native, nativeCgoFloor)
}

func TestCgoIncludes_NativeBridge(t *testing.T) {
	repoRoot := findRepoRoot(t)
	checked := 0

	walkRepoFiles(t, repoRoot, func(file repoFile) {
		if !isCgoSource(file) {
			return
		}

		// Files inside the platform packages include their own headers.
		if strings.HasPrefix(file.rel, bridgePackageDirPrefix) {
			return
		}

		checked++

		content, readErr := os.ReadFile(file.abs)
		if readErr != nil {
			t.Fatalf("ReadFile(%s) error = %v", file.rel, readErr)
		}

		for _, match := range relativeIncludePattern.FindAllStringSubmatch(string(content), -1) {
			include := match[1]
			if strings.Contains(include, "platform/") {
				continue
			}

			t.Errorf(
				"%s includes %q; native headers live in "+
					"internal/adapter/platform/<os>/ and are reached through a "+
					"path containing platform/",
				file.rel,
				include,
			)
		}
	})

	assertWalkedAtLeast(t, "sources outside the platform packages", checked, bulkWalkFloor)
}

// modulePath is this module's import path, used to turn a directory into an
// import path.
const modulePath = "github.com/y3owk1n/neru/v2"

// bridgeConsumerFloor is the fewest package to bridge edges expected (nineteen
// today). Fewer than ten means the matching broke.
const bridgeConsumerFloor = 10

// compiledNativeExtensions are the files that make a package compile objects.
// A header defines no symbols, so a package with only headers still needs the
// import.
var compiledNativeExtensions = map[string]bool{".m": true, ".c": true}

// bridgeConsumer is how one package outside the bridges uses them. includes
// maps each bridge to the file that includes its header, for the failure
// message.
type bridgeConsumer struct {
	includes   map[string]string
	imports    map[string]bool
	ownsNative bool
}

// Only the import links the native code (ADR 0009). A transitive import fails
// with an undefined symbol on macOS once the middle package changes.
func TestCgoIncludes_HeaderConsumers(t *testing.T) {
	repoRoot := findRepoRoot(t)
	fileSet := token.NewFileSet()
	checked := 0

	consumers := map[string]*bridgeConsumer{}

	consumerFor := func(dir string) *bridgeConsumer {
		if consumers[dir] == nil {
			consumers[dir] = &bridgeConsumer{
				includes: map[string]string{},
				imports:  map[string]bool{},
			}
		}

		return consumers[dir]
	}

	walkRepoFiles(t, repoRoot, func(file repoFile) {
		if !isCgoSource(file) || strings.HasSuffix(file.name, "_test.go") {
			return
		}

		// The bridges include their own headers.
		if strings.HasPrefix(file.rel, bridgePackageDirPrefix) {
			return
		}

		checked++

		if compiledNativeExtensions[filepath.Ext(file.name)] {
			consumerFor(file.dir).ownsNative = true
		}

		content, readErr := os.ReadFile(file.abs)
		if readErr != nil {
			t.Fatalf("ReadFile(%s) error = %v", file.rel, readErr)
		}

		for _, match := range relativeIncludePattern.FindAllStringSubmatch(string(content), -1) {
			bridgeDir := path.Dir(path.Join(file.dir, match[1]))
			if !strings.HasPrefix(bridgeDir, bridgePackageDirPrefix) {
				continue
			}

			consumerFor(file.dir).includes[bridgeDir] = file.rel
		}

		if isNativeSource(file) {
			return
		}

		parsed, parseErr := parser.ParseFile(fileSet, file.abs, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Fatalf("ParseFile(%s) error = %v", file.rel, parseErr)
		}

		for _, imported := range parsed.Imports {
			importPath := strings.Trim(imported.Path.Value, `"`)

			bridgeDir, isModuleImport := strings.CutPrefix(importPath, modulePath+"/")
			if !isModuleImport || !strings.HasPrefix(bridgeDir, bridgePackageDirPrefix) {
				continue
			}

			consumerFor(file.dir).imports[bridgeDir] = true
		}
	})

	var offenders []string

	edges := 0

	for consumerDir, consumer := range consumers {
		for bridgeDir, includingFile := range consumer.includes {
			edges++

			if consumer.ownsNative || consumer.imports[bridgeDir] {
				continue
			}

			offenders = append(offenders, fmt.Sprintf(
				"%s\t%s includes a header of %s; add `import _ %q` to a file "+
					"built for that platform",
				includingFile, consumerDir, bridgeDir, modulePath+"/"+bridgeDir,
			))
		}
	}

	reportOffenders(t, offenders,
		"package includes a bridge header, compiles no native source of its "+
			"own, and never imports the bridge whose objects that header declares")

	assertWalkedAtLeast(t, "sources that could include a bridge header", checked, bulkWalkFloor)
	assertWalkedAtLeast(t, "package-to-bridge include edges", edges, bridgeConsumerFloor)
}
