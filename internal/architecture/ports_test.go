package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// docGoFile is the package-comment file name skipped by file-scanning checks.
const docGoFile = "doc.go"

// portsWithoutOwnMock exempts *Port interfaces that are only embedded in a
// larger port and tested through its mock. Empty today.
var portsWithoutOwnMock = map[string]string{}

// portMockFloor is the fewest ports TestPortMocks expects to check.
// Thirteen exist today. It catches a walk that lost internal/ports.
const portMockFloor = 12

// Without a mock, tests grow hand-rolled fakes that go stale.
func TestPortMocks(t *testing.T) {
	repoRoot := findRepoRoot(t)
	portNames := interfaceNamesIn(t, filepath.Join(repoRoot, "internal", "ports"))
	mockNames := typeNamesIn(t, filepath.Join(repoRoot, "internal", "ports", "mocks"))
	checked := 0

	for _, name := range portNames {
		if !strings.HasSuffix(name, "Port") {
			continue
		}

		if _, exempt := portsWithoutOwnMock[name]; exempt {
			continue
		}

		checked++

		if _, ok := mockNames["Mock"+name]; !ok {
			t.Errorf(
				"ports.%s has no Mock%s in internal/ports/mocks; every port "+
					"needs a mock (docs/contributing/porting.md, Tier 1)",
				name,
				name,
			)
		}
	}

	assertWalkedAtLeast(t, "ports needing a mock", checked, portMockFloor)
}

func TestMockExemptions(t *testing.T) {
	repoRoot := findRepoRoot(t)
	portsDir := filepath.Join(repoRoot, "internal", "ports")
	portNames := interfaceNamesIn(t, portsDir)
	mockNames := typeNamesIn(t, filepath.Join(portsDir, "mocks"))
	embedded := embeddedInterfaceNamesIn(t, portsDir)

	declared := make(map[string]bool, len(portNames))
	for _, name := range portNames {
		declared[name] = true
	}

	for name, reason := range portsWithoutOwnMock {
		_, hasMock := mockNames["Mock"+name]

		switch {
		case !declared[name]:
			t.Errorf(
				"ports.%s is in the mock-exemption list (%q) but no longer exists; "+
					"remove the entry",
				name,
				reason,
			)
		case !embedded[name]:
			t.Errorf(
				"ports.%s is in the mock-exemption list (%q) but no port embeds it "+
					"any more, so it is injected on its own and needs a mock; "+
					"remove the entry",
				name,
				reason,
			)
		case hasMock:
			t.Errorf(
				"ports.%s is in the mock-exemption list (%q) but Mock%s exists; "+
					"remove the entry",
				name,
				reason,
				name,
			)
		}
	}
}

// embeddedInterfaceNamesIn returns the names of the interfaces another
// interface in the package embeds.
func embeddedInterfaceNamesIn(t *testing.T, dir string) map[string]bool {
	t.Helper()

	embedded := map[string]bool{}

	for _, decl := range typeDeclsIn(t, dir) {
		iface, isInterface := decl.Type.(*ast.InterfaceType)
		if !isInterface {
			continue
		}

		for _, field := range iface.Methods.List {
			if ident, isIdent := field.Type.(*ast.Ident); isIdent && len(field.Names) == 0 {
				embedded[ident.Name] = true
			}
		}
	}

	return embedded
}

// interfaceNamesIn returns the exported interface type names declared in a
// package directory, skipping test files.
func interfaceNamesIn(t *testing.T, dir string) []string {
	t.Helper()

	var names []string

	for _, decl := range typeDeclsIn(t, dir) {
		if _, isInterface := decl.Type.(*ast.InterfaceType); !isInterface {
			continue
		}

		if decl.Name.IsExported() {
			names = append(names, decl.Name.Name)
		}
	}

	return names
}

// typeNamesIn returns every exported type name declared in a package directory.
func typeNamesIn(t *testing.T, dir string) map[string]struct{} {
	t.Helper()

	names := make(map[string]struct{})

	for _, decl := range typeDeclsIn(t, dir) {
		if decl.Name.IsExported() {
			names[decl.Name.Name] = struct{}{}
		}
	}

	return names
}

func typeDeclsIn(t *testing.T, dir string) []*ast.TypeSpec {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%s) error = %v", dir, err)
	}

	fileSet := token.NewFileSet()

	var specs []*ast.TypeSpec

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		parsed, parseErr := parser.ParseFile(fileSet, filepath.Join(dir, name), nil, 0)
		if parseErr != nil {
			t.Fatalf("ParseFile(%s) error = %v", name, parseErr)
		}

		for _, decl := range parsed.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.TYPE {
				continue
			}

			for _, spec := range genDecl.Specs {
				if typeSpec, isType := spec.(*ast.TypeSpec); isType {
					specs = append(specs, typeSpec)
				}
			}
		}
	}

	return specs
}

// The assertion makes a broken mock fail to compile in the mocks package.
func TestMockInterfaceAssertions(t *testing.T) {
	t.Parallel()

	repoRoot := findRepoRoot(t)
	mocksDir := filepath.Join(repoRoot, "internal", "ports", "mocks")

	entries, err := os.ReadDir(mocksDir)
	if err != nil {
		t.Fatalf("reading mocks dir: %v", err)
	}

	mockTypePattern := regexp.MustCompile(`(?m)^type (Mock\w+) struct`)
	assertionPattern := regexp.MustCompile(`\(\*(Mock\w+)\)\(nil\)`)

	declared := map[string]string{} // mock type -> file
	asserted := map[string]bool{}

	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
			name == docGoFile {
			continue
		}

		content, readErr := os.ReadFile(filepath.Join(mocksDir, name))
		if readErr != nil {
			t.Fatalf("reading %s: %v", name, readErr)
		}

		for _, match := range mockTypePattern.FindAllStringSubmatch(string(content), -1) {
			declared[match[1]] = name
		}

		for _, match := range assertionPattern.FindAllStringSubmatch(string(content), -1) {
			asserted[match[1]] = true
		}
	}

	if len(declared) == 0 {
		t.Fatal("found no mock types under internal/ports/mocks; the scan is broken")
	}

	for mockType, file := range declared {
		if !asserted[mockType] {
			t.Errorf(
				"internal/ports/mocks/%s declares %s but no compile-time interface "+
					"assertion for it; add `var _ ports.<Interface> = (*%s)(nil)` so "+
					"drift from the interface fails in this package, not at a consumer",
				file, mockType, mockType,
			)
		}
	}
}
