package architecture_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// domainPackageDir is where domain.Mode is declared, as the shared walker
// spells it. domainPackagePath is its import path.
const (
	domainPackageDir  = "internal/domain"
	domainPackagePath = modulePath + "/" + domainPackageDir
)

// domainModeTypeName is the type of the navigation mode constants. They are
// read from the domain package, so a new mode is checked once it's declared.
const domainModeTypeName = "Mode"

// modeConstantFloor is the fewest domain.Mode constants expected (six today).
// Switches are found by these constants, so finding none would pass every
// switch.
const modeConstantFloor = 5

// modeSwitchFloor is the fewest switch statements expected in
// internal/app/modes. Five exist today. It catches a walk that lost the
// package.
const modeSwitchFloor = 3

// modeSwitchRule is the rule a failure states, with the doc behind it.
const modeSwitchRule = "behavior only some modes have is an optional extension — a " +
	"narrow unexported interface in extensions.go, named for what it does and " +
	"reached with a comma-ok assertion through activeModeExtension — never an arm " +
	"of a switch over domain.Mode (internal/app/modes/AGENTS.md, the " +
	"optional-extension contract)"

// knownModeSwitchExemptions are the switches over domain.Mode still in
// internal/app/modes, keyed by "<file>:<scope>", each with its reason. Add an
// entry only when converting the switch is too big for the same change.
var knownModeSwitchExemptions = map[string]string{
	"internal/app/modes/indicator_polling.go:handlerState.modeIndicatorEnabled": "" +
		"every arm reads a different field of config.ModeIndicator — one per " +
		"registered mode, plus the idle arm — so the axis is carried by all five " +
		"modes, which by this guide's own criterion (monitor-move refresh is core " +
		"\"because all five modes participate\") makes it a sixth method on Mode " +
		"rather than an optional extension. That is a change to the interface, its " +
		"five implementations and every test fake that satisfies it, which is a " +
		"different change from landing this pin",
}

// Behavior only some modes have belongs in an optional extension. The
// exhaustive linter catches incomplete switches, and this catches complete
// ones too. If/else chains over the constants are left to review.
func TestModeHandlerNoModeSwitch(t *testing.T) {
	offenders, judged := modeSwitchesIn(
		modeHandlerSourceFiles(t),
		domainModeConstants(t),
	)

	for _, offender := range offenders {
		if _, known := knownModeSwitchExemptions[offender.site()]; known {
			continue
		}

		t.Errorf(
			"%s: %s switches over domain.Mode (%s); %s",
			offender.position, offender.scope,
			strings.Join(offender.arms, ", "), modeSwitchRule,
		)
	}

	assertWalkedAtLeast(
		t, "switch statements in "+modeHandlerPackageDir, judged, modeSwitchFloor,
	)
}

func TestModeSwitchExemptions(t *testing.T) {
	offenders, _ := modeSwitchesIn(modeHandlerSourceFiles(t), domainModeConstants(t))

	switching := make(map[string]bool, len(offenders))
	for _, offender := range offenders {
		switching[offender.site()] = true
	}

	for site, reason := range knownModeSwitchExemptions {
		if switching[site] {
			continue
		}

		t.Errorf(
			"known exemption %s no longer switches over domain.Mode (%q); delete "+
				"its entry",
			site, reason,
		)
	}
}

func TestModeSwitchPin_Catches(t *testing.T) {
	for _, breach := range modeSwitchBreaches() {
		offenders, _ := modeSwitchesIn(
			[]modeHandlerFile{parseModeSwitchFixture(t, breach.source)},
			fixtureModeConstants(),
		)

		if len(offenders) == 0 {
			t.Errorf("the pin reports nothing when %s", breach.name)
		}
	}
}

func TestModeSwitchPin_OtherSwitches(t *testing.T) {
	for _, allowed := range modeSwitchNonBreaches() {
		offenders, _ := modeSwitchesIn(
			[]modeHandlerFile{parseModeSwitchFixture(t, allowed.source)},
			fixtureModeConstants(),
		)

		if len(offenders) > 0 {
			t.Errorf(
				"the pin reports %s, which breaks no rule: %s",
				allowed.name, offenders[0].scope,
			)
		}
	}
}

// modeSwitch is one switch statement that discriminates on a domain.Mode value.
type modeSwitch struct {
	// file is the slash-relative path of the file holding the switch.
	file string
	// position is that path with the line number, so a failure is clickable.
	position string
	// scope is the declaration the switch sits in.
	scope string
	// arms are the mode constants the switch matches on, in source order.
	arms []string
}

// site is the exemption list key. It has no line number, so it survives edits
// above the switch.
func (s modeSwitch) site() string {
	return fmt.Sprintf("%s:%s", s.file, s.scope)
}

// modeSwitchesIn returns every switch over domain.Mode in the given files, and
// how many switch statements it checked. The count feeds the floor.
func modeSwitchesIn(files []modeHandlerFile, constants map[string]bool) ([]modeSwitch, int) {
	var (
		offenders []modeSwitch
		judged    int
	)

	for _, file := range files {
		qualifier, importsDomain := domainQualifier(file.syntax)

		forEachSwitchStatement(file, func(scope string, stmt *ast.SwitchStmt) {
			judged++

			if !importsDomain {
				return
			}

			arms := modeConstantsMatchedBy(stmt, qualifier, constants)
			if len(arms) == 0 {
				return
			}

			offenders = append(offenders, modeSwitch{
				file: file.path,
				position: fmt.Sprintf(
					"%s:%d", file.path, file.fileSet.Position(stmt.Pos()).Line,
				),
				scope: scope,
				arms:  arms,
			})
		})
	}

	return offenders, judged
}

// forEachSwitchStatement calls visit for each switch statement in a file, with
// the enclosing declaration's name. A switch in a function literal gets the
// outer function's name, so exemption keys stay stable.
func forEachSwitchStatement(file modeHandlerFile, visit func(scope string, stmt *ast.SwitchStmt)) {
	for _, decl := range file.syntax.Decls {
		scope := "a package-level declaration"

		if funcDecl, isFunc := decl.(*ast.FuncDecl); isFunc {
			scope = funcName(funcDecl)
		}

		ast.Inspect(decl, func(node ast.Node) bool {
			if stmt, isSwitch := node.(*ast.SwitchStmt); isSwitch {
				visit(scope, stmt)
			}

			return true
		})
	}
}

// modeConstantsMatchedBy returns the mode constants a switch discriminates on,
// in source order and without repeats.
//
// Only the tag and case expressions are read, and call arguments are skipped.
// So `switch h.enabledFor(domain.ModeGrid)` passes while
// `case h.activeMode() == domain.ModeHints` is reported.
func modeConstantsMatchedBy(
	stmt *ast.SwitchStmt,
	qualifier string,
	constants map[string]bool,
) []string {
	var (
		matched []string
		seen    = make(map[string]bool)
	)

	var read func(node ast.Node) bool

	read = func(node ast.Node) bool {
		if call, isCall := node.(*ast.CallExpr); isCall {
			// The callee is still read. Its arguments are not.
			ast.Inspect(call.Fun, read)

			return false
		}

		name, isConstant := qualifiedConstant(node, qualifier)
		if !isConstant || !constants[name] || seen[name] {
			return true
		}

		seen[name] = true
		matched = append(matched, qualifier+"."+name)

		return true
	}

	collect := func(expr ast.Expr) {
		ast.Inspect(expr, read)
	}

	if stmt.Tag != nil {
		collect(stmt.Tag)
	}

	for _, statement := range stmt.Body.List {
		clause, isCase := statement.(*ast.CaseClause)
		if !isCase {
			continue
		}

		for _, expr := range clause.List {
			collect(expr)
		}
	}

	return matched
}

// qualifiedConstant reports the name a node selects from the given package
// qualifier, such as "ModeGrid" for domain.ModeGrid.
func qualifiedConstant(node ast.Node, qualifier string) (string, bool) {
	selector, isSelector := node.(*ast.SelectorExpr)
	if !isSelector {
		return "", false
	}

	pkg, isIdent := selector.X.(*ast.Ident)
	if !isIdent || pkg.Name != qualifier {
		return "", false
	}

	return selector.Sel.Name, true
}

// domainQualifier returns the name a file imports the domain package under,
// alias included, or false when it doesn't import it. Dot imports aren't
// handled. The repo has none.
func domainQualifier(file *ast.File) (string, bool) {
	for _, spec := range file.Imports {
		path, unquoteErr := strconv.Unquote(spec.Path.Value)
		if unquoteErr != nil || path != domainPackagePath {
			continue
		}

		if spec.Name == nil {
			return "domain", true
		}

		return spec.Name.Name, spec.Name.Name != "." && spec.Name.Name != "_"
	}

	return "", false
}

// domainModeConstants returns the constants the domain package declares with
// type Mode, read from the tree so new modes need no edit here.
func domainModeConstants(t *testing.T) map[string]bool {
	t.Helper()

	fileSet := token.NewFileSet()
	names := make(map[string]bool)

	for _, file := range goFiles(t) {
		if file.dir != domainPackageDir {
			continue
		}

		collectModeConstants(parseRepoGoFile(t, fileSet, file.absPath, file.relPath), names)
	}

	assertWalkedAtLeast(t, "domain."+domainModeTypeName+" constants", len(names), modeConstantFloor)

	return names
}

// collectModeConstants adds the Mode constants a file declares to names. As in
// Go, the type applies to later specs in a const block, so the whole iota
// block counts.
func collectModeConstants(file *ast.File, names map[string]bool) {
	for _, decl := range file.Decls {
		genDecl, isGenDecl := decl.(*ast.GenDecl)
		if !isGenDecl || genDecl.Tok != token.CONST {
			continue
		}

		carried := ""

		for _, spec := range genDecl.Specs {
			valueSpec, isValueSpec := spec.(*ast.ValueSpec)
			if !isValueSpec {
				continue
			}

			switch {
			case valueSpec.Type != nil:
				carried = ""
				if ident, isIdent := valueSpec.Type.(*ast.Ident); isIdent {
					carried = ident.Name
				}
			case len(valueSpec.Values) > 0:
				carried = ""
			}

			if carried != domainModeTypeName {
				continue
			}

			for _, name := range valueSpec.Names {
				names[name.Name] = true
			}
		}
	}
}

// modeSwitchFixture is a source file for testing the pin, with a description.
type modeSwitchFixture struct {
	name   string
	source string
}

// fixtureModeConstants replaces domainModeConstants in fixtures, so they don't
// depend on the tree.
func fixtureModeConstants() map[string]bool {
	return map[string]bool{
		"ModeIdle": true, "ModeHints": true, "ModeGrid": true,
		"ModeScroll": true, "ModeRecursiveGrid": true, "ModeMonitorSelect": true,
	}
}

// fixturePreamble opens each fixture with the domain import.
const fixturePreamble = "package modes\n\nimport \"" + domainPackagePath + "\"\n\n"

// modeSwitchBreaches are the shapes a mode switch takes. All compile, and the
// first two lint clean.
func modeSwitchBreaches() []modeSwitchFixture {
	return []modeSwitchFixture{
		{
			name: "a complete switch names every mode and leaves three arms empty",
			source: fixturePreamble + `
func (h *handlerState) resetInput() {
	switch h.appState.CurrentMode() {
	case domain.ModeHints:
		h.hints.Context.Reset()
	case domain.ModeGrid, domain.ModeRecursiveGrid:
		h.grid.Reset()
	case domain.ModeIdle, domain.ModeScroll, domain.ModeMonitorSelect:
	}
}
`,
		},
		{
			name: "a complete switch answers a value, with a default arm as well",
			source: fixturePreamble + `
func (h *handlerState) followsSelection(mode domain.Mode) bool {
	switch mode {
	case domain.ModeHints, domain.ModeGrid, domain.ModeRecursiveGrid:
		return true
	case domain.ModeIdle, domain.ModeScroll, domain.ModeMonitorSelect:
		return false
	default:
		return false
	}
}
`,
		},
		{
			name: "an incomplete switch names one mode, which the linter also reports",
			source: fixturePreamble + `
func (h *handlerState) resetInput() {
	switch h.appState.CurrentMode() {
	case domain.ModeHints:
		h.hints.Context.Reset()
	}
}
`,
		},
		{
			name: "a tagless switch compares against the mode constants instead",
			source: fixturePreamble + `
func (h *handlerState) resetInput() {
	mode := h.appState.CurrentMode()

	switch {
	case mode == domain.ModeHints:
		h.hints.Context.Reset()
	case mode != domain.ModeScroll:
		h.grid.Reset()
	}
}
`,
		},
		{
			name: "the switch is written inside a function literal",
			source: fixturePreamble + `
func (h *handlerState) resetInput() {
	h.each(func(mode domain.Mode) {
		switch mode {
		case domain.ModeHints:
			h.hints.Context.Reset()
		case domain.ModeIdle, domain.ModeGrid, domain.ModeScroll,
			domain.ModeRecursiveGrid, domain.ModeMonitorSelect:
		}
	})
}
`,
		},
		{
			name: "a case compares the answer of a call against a mode constant",
			source: fixturePreamble + `
func (h *handlerState) resetInput() {
	switch {
	case h.activeMode() == domain.ModeHints:
		h.hints.Context.Reset()
	case h.activeMode() == domain.ModeGrid:
		h.grid.Reset()
	}
}
`,
		},
		{
			name: "the domain package is imported under another name",
			source: "package modes\n\nimport neru \"" + domainPackagePath + "\"\n\n" + `
func (h *handlerState) resetInput() {
	switch h.appState.CurrentMode() {
	case neru.ModeHints:
		h.hints.Context.Reset()
	case neru.ModeIdle, neru.ModeGrid, neru.ModeScroll,
		neru.ModeRecursiveGrid, neru.ModeMonitorSelect:
	}
}
`,
		},
	}
}

// modeSwitchNonBreaches are the shapes the pin must not report.
func modeSwitchNonBreaches() []modeSwitchFixture {
	return []modeSwitchFixture{
		{
			name: "a switch on a key, with mode constants only in its arms",
			source: fixturePreamble + `
func (h *handlerState) handleKey(key string) {
	switch key {
	case "g":
		h.activate(domain.ModeGrid)
	case "s":
		h.activate(domain.ModeScroll)
	default:
		h.activate(domain.ModeIdle)
	}
}
`,
		},
		{
			name: "a switch over another vocabulary the domain package publishes",
			source: fixturePreamble + `
func (h *handlerState) handleCommand(command string) {
	switch command {
	case domain.CommandPing:
		h.pong()
	case domain.CommandStop:
		h.stop()
	}
}
`,
		},
		{
			name: "an if that compares the active mode, which the package does everywhere",
			source: fixturePreamble + `
func (h *handlerState) refresh() {
	if h.appState.CurrentMode() == domain.ModeIdle {
		return
	}

	switch h.strategy {
	case "vision":
		h.walkVision()
	}
}
`,
		},
		{
			name: "a switch on what a helper answers about a named mode",
			source: fixturePreamble + `
func (h *handlerState) poll() {
	switch h.indicatorEnabledFor(domain.ModeGrid) {
	case true:
		h.draw()
	case false:
		h.stop()
	}
}
`,
		},
		{
			name: "a mode-typed switch in a file that reaches the constants through no import",
			source: "package modes\n\n" + `
func (h *handlerState) resetInput() {
	switch h.mode {
	case modeHints:
		h.hints.Context.Reset()
	}
}
`,
		},
	}
}

// parseModeSwitchFixture parses one fixture as a mode handler package file.
func parseModeSwitchFixture(t *testing.T, source string) modeHandlerFile {
	t.Helper()

	fileSet := token.NewFileSet()

	parsed, parseErr := parser.ParseFile(
		fileSet, "fixture.go", source, parser.SkipObjectResolution,
	)
	if parseErr != nil {
		t.Fatalf("parsing the fixture: %v", parseErr)
	}

	return modeHandlerFile{
		path:    modeHandlerPackageDir + "/fixture.go",
		syntax:  parsed,
		fileSet: fileSet,
	}
}
