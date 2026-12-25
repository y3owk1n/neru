package architecture_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

const forbiddenImport = "github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"

func TestDarwinImportBoundary(t *testing.T) {
	repoRoot := findRepoRoot(t)
	fileSet := token.NewFileSet()
	checked := 0

	walkRepoFiles(t, repoRoot, func(file repoFile) {
		if filepath.Ext(file.name) != goExt {
			return
		}

		// Darwin files may import the bridge, by file name or by a darwin
		// directory. TestPlatformPackageTags requires the build tag
		// in such a directory.
		if strings.Contains(file.rel, "/darwin/") ||
			strings.HasSuffix(file.rel, "_darwin.go") ||
			strings.HasSuffix(file.rel, "integration_darwin_test.go") {
			return
		}

		parsedFile, parseErr := parser.ParseFile(fileSet, file.abs, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Fatalf("ParseFile(%s) error = %v", file.rel, parseErr)
		}

		checked++

		for _, imp := range parsedFile.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if importPath == forbiddenImport {
				t.Errorf("%s imports forbidden darwin platform package", file.rel)
			}
		}
	})

	assertWalkedAtLeast(t, "Go files that may not reach the darwin bridge", checked, bulkWalkFloor)
}
