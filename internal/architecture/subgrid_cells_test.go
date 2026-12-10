package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// subgridCellDecider is the one package allowed to compute subgrid cells. It
// holds SubgridCells.
const subgridCellDecider = "internal/domain/grid"

// subgridKeySetCall and subgridCellSetCall return a subgrid's keys and the
// rectangles they sit on.
const (
	subgridKeySetCall  = "SubgridKeys"
	subgridCellSetCall = "SubgridCells"
)

// subgridDrawBackendFloor is the fewest subgrid layouts the test expects to
// find, the macOS overlay's and the one Linux and Windows share
// (render/grid SubgridIn).
const subgridDrawBackendFloor = 2

// TestSubgridCellsOnce keeps the drawn cell and the cursor target
// in the same rectangle (#1287). It fails when code outside internal/domain/grid
// asks for a subgrid's keys without also calling SubgridCells. It parses
// source, so it sees the Linux and Windows draw code from a macOS host.
func TestSubgridCellsOnce(t *testing.T) {
	fileSet := token.NewFileSet()
	checked := 0

	for _, file := range goFiles(t) {
		if file.dir == subgridCellDecider {
			continue
		}

		parsed, parseErr := parser.ParseFile(
			fileSet,
			file.absPath,
			nil,
			parser.SkipObjectResolution,
		)
		if parseErr != nil {
			t.Fatalf("ParseFile(%s) error = %v", file.relPath, parseErr)
		}

		for _, decl := range parsed.Decls {
			funcDecl, isFunc := decl.(*ast.FuncDecl)
			if !isFunc || funcDecl.Body == nil {
				continue
			}

			if !callsAnyMethod(funcDecl.Body, []string{subgridKeySetCall}) {
				continue
			}

			checked++

			if callsAnyMethod(funcDecl.Body, []string{subgridCellSetCall}) {
				continue
			}

			t.Errorf(
				"%s: %s draws a subgrid's keys but not its cells; the rectangles "+
					"come from grid.%s, because the manager moves the cursor into "+
					"the same ones and a second answer here is a cell drawn "+
					"somewhere other than where it clicks",
				file.relPath, funcDecl.Name.Name, subgridCellSetCall,
			)
		}
	}

	// Catches every backend renaming its draw.
	assertWalkedAtLeast(
		t,
		"functions outside "+subgridCellDecider+" calling "+subgridKeySetCall,
		checked,
		subgridDrawBackendFloor,
	)
}
