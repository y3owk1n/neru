package architecture_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const modulePrefix = "github.com/y3owk1n/neru/v2/"

func TestDomainPure(t *testing.T) {
	forbidden := []string{
		"internal/adapter",
		"internal/app",
		"internal/cli",
	}

	for _, file := range goFiles(t) {
		if !strings.HasPrefix(file.relPath, "internal/domain/") {
			continue
		}

		for _, imported := range importsOf(t, file.absPath) {
			for _, banned := range forbidden {
				if !strings.HasPrefix(imported, banned) {
					continue
				}

				t.Errorf(
					"%s imports %s; internal/domain must stay pure — "+
						"depend on ports instead and let the composition root inject an adapter",
					file.relPath,
					imported,
				)
			}
		}
	}
}

// innerLayers are the packages below the application layer. None may import
// it.
var innerLayers = []string{
	"internal/domain/",
	"internal/ports/",
	"internal/derrors/",
	"internal/adapter/",
	"internal/flagref/",
	"internal/supportref/",
	"internal/describe/",
}

func TestInfraNoAppImport(t *testing.T) {
	for _, file := range goFiles(t) {
		if !isInnerLayer(file.relPath) {
			continue
		}

		for _, imported := range importsOf(t, file.absPath) {
			if !strings.HasPrefix(imported, "internal/app") {
				continue
			}

			t.Errorf(
				"%s imports %s; the domain, port and adapter layers must not "+
					"depend on the app or UI layer — move the shared type down, "+
					"or invert the dependency with a port",
				file.relPath,
				imported,
			)
		}
	}
}

func isInnerLayer(relPath string) bool {
	for _, layer := range innerLayers {
		if strings.HasPrefix(relPath, layer) {
			return true
		}
	}

	return false
}

// sharedInfraPackages may be imported from anywhere. They are shared plumbing
// with no port:
//
//   - adapter/ipc       the CLI/daemon wire protocol (the CLI is its client).
//   - adapter/logger    logger construction and log-path resolution.
//   - adapter/platform  the SystemPort factory, the doctor Profile, and the
//     procattr flag that stops Windows giving a spawned child a console.
var sharedInfraPackages = []string{
	"internal/adapter/ipc",
	"internal/adapter/logger",
	"internal/adapter/platform",
}

// compositionRootFiles wire concrete adapters to ports, so they may import
// adapters.
var compositionRootFiles = []string{
	"internal/app/wiring.go",
	"internal/app/startup_phases.go",
	"cmd/neru/main.go",
}

// knownLayeringExceptions are bad edges not yet fixed, each with a reason.
// Keep it empty unless a violation can't be fixed in the same change.
var knownLayeringExceptions = map[string]string{}

func TestAppInfraViaPorts(t *testing.T) {
	for _, file := range goFiles(t) {
		if !isApplicationLayer(file.relPath) {
			continue
		}

		if slices.Contains(compositionRootFiles, file.relPath) {
			continue
		}

		// Build tagged files are Tier 2 platform dispatch and may import
		// platform packages.
		if isPlatformDispatchFile(file.base) {
			continue
		}

		if _, known := knownLayeringExceptions[file.relPath]; known {
			continue
		}

		for _, imported := range importsOf(t, file.absPath) {
			if !strings.HasPrefix(imported, "internal/adapter") {
				continue
			}

			if isSharedInfraPackage(imported) {
				continue
			}

			t.Errorf(
				"%s imports %s; application code must depend on internal/ports "+
					"and let the composition root inject the adapter "+
					"(docs/contributing/porting.md, The Three Tiers)",
				file.relPath,
				imported,
			)
		}
	}
}

func TestLayeringExceptions(t *testing.T) {
	for relPath, reason := range knownLayeringExceptions {
		absPath := filepath.Join(findRepoRoot(t), filepath.FromSlash(relPath))

		_, statErr := os.Stat(absPath)
		if statErr != nil {
			t.Errorf("known exception %s no longer exists; remove it from the list", relPath)

			continue
		}

		stillViolates := false

		for _, imported := range importsOf(t, absPath) {
			if strings.HasPrefix(imported, "internal/adapter") &&
				!isSharedInfraPackage(imported) {
				stillViolates = true

				break
			}
		}

		if !stillViolates {
			t.Errorf(
				"known exception %s no longer imports infra (%q) — delete its entry",
				relPath,
				reason,
			)
		}
	}
}

func isApplicationLayer(relPath string) bool {
	return strings.HasPrefix(relPath, "internal/app/") ||
		strings.HasPrefix(relPath, "internal/cli/") ||
		strings.HasPrefix(relPath, "cmd/")
}

func isSharedInfraPackage(imported string) bool {
	for _, shared := range sharedInfraPackages {
		if imported == shared || strings.HasPrefix(imported, shared+"/") {
			return true
		}
	}

	return false
}

// isPlatformDispatchFile reports whether a filename marks a build-tagged
// platform slot, using the same suffix vocabulary as platform_slots_test.go.
func isPlatformDispatchFile(base string) bool {
	name := strings.TrimSuffix(base, ".go")

	for segment := range strings.SplitSeq(name, "_") {
		switch segment {
		case osDarwin, osLinux, osWindows, "other", "unix":
			return true
		}
	}

	return false
}

// importsOf returns the module-relative import paths of a Go file, dropping
// stdlib and third-party imports.
func importsOf(t *testing.T, path string) []string {
	t.Helper()

	fileSet := token.NewFileSet()

	parsed, err := parser.ParseFile(fileSet, path, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("ParseFile(%s) error = %v", path, err)
	}

	imports := make([]string, 0, len(parsed.Imports))

	for _, spec := range parsed.Imports {
		importPath := strings.Trim(spec.Path.Value, `"`)

		after, isLocal := strings.CutPrefix(importPath, modulePrefix)
		if !isLocal {
			continue
		}

		imports = append(imports, after)
	}

	return imports
}
