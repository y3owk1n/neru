package architecture_test

import (
	"go/ast"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// validatorLadder runs every config validator in order. A validator it doesn't
// call never runs.
const validatorLadder = "ValidateWithWarnings"

// validatorPrefix is the name prefix the ladder's steps share. With no
// interface or registry, it's how validators are found.
const validatorPrefix = "Validate"

// plainValidator is the ladder's other entry point and delegates to it. It has
// the same text as validatorPrefix but is a method name.
const plainValidator = "Validate"

// defaultsBuilder assembles the shared defaults. Every schema field must be
// assigned by name in it or in a function it calls.
const defaultsBuilder = "newDefaultConfig"

// ladderEntryPoints are the Validate* methods that start the ladder, mapped to
// why they can't be steps in it. TestValidatorLadderExemptions keeps
// the list from going stale.
var ladderEntryPoints = map[string]string{
	plainValidator:  "the plain entry point; it delegates to " + validatorLadder,
	validatorLadder: "the ladder itself, which cannot be a step in itself",
}

// exemptedDefaults lists schema fields, keyed Type.Field, that have no default
// and no structural reason to lack one. Empty on purpose. Any entry needs a
// written reason.
var exemptedDefaults = map[string]string{}

// minSchemaFields is the fewest schema fields the walk may find. It finds a
// few hundred today.
const minSchemaFields = 150

// minLadderSteps catches a broken AST walk. A renamed ladder or receiver would
// otherwise pass with zero steps.
const minLadderSteps = 15

// bindingWalk reads every action string the config can dispatch. A validator
// that uses it reads every section, so it runs after the validators for those
// sections.
const bindingWalk = "eachBindingAction"

// minBindingWalks is the fewest binding walk users the ordering check expects.
// Two validators use the walk today.
const minBindingWalks = 2

// See docs/adr/0006-config-options-get-guardrails-not-generation.md.
func TestValidatorLadder(t *testing.T) {
	declared := declaredConfigValidators(t)
	called := validatorsCalledByLadder(t)

	if len(called) < minLadderSteps {
		t.Fatalf(
			"found only %d validator calls in Config.%s, expected at least %d; "+
				"the AST walk is broken and this check would pass vacuously",
			len(called), validatorLadder, minLadderSteps,
		)
	}

	for _, name := range declared {
		if called[name] {
			continue
		}

		if _, isEntryPoint := ladderEntryPoints[name]; isEntryPoint {
			continue
		}

		t.Errorf(
			"Config.%s is declared in internal/config but never called by Config.%s, "+
				"so it never runs; add it to the ladder, or delete it",
			name, validatorLadder,
		)
	}
}

func TestValidatorLadderExemptions(t *testing.T) {
	declared := declaredConfigValidators(t)
	called := validatorsCalledByLadder(t)

	for name, reason := range ladderEntryPoints {
		switch {
		case !slices.Contains(declared, name):
			t.Errorf(
				"ladderEntryPoints names Config.%s, which is not a %s* method on *Config; "+
					"drop the entry (%s)",
				name, validatorPrefix, reason,
			)
		case called[name]:
			t.Errorf(
				"ladderEntryPoints names Config.%s, which Config.%s now calls; "+
					"drop the entry (%s)",
				name, validatorLadder, reason,
			)
		}
	}

	// The plain entry point is exempt because it delegates. If it stopped, the
	// exemption would hide a second ladder.
	if !methodCalls(t, configMethodDecl(t, plainValidator), validatorLadder) {
		t.Errorf(
			"Config.%s no longer calls Config.%s; it is exempt from the wiring "+
				"check only because it delegates, so it now hides whatever it does instead",
			plainValidator, validatorLadder,
		)
	}
}

// Steps that read every binding come last (#1270).
func TestBindingWalksEndLadder(t *testing.T) {
	order := ladderCallOrder(t)
	walks := validatorsWalkingBindings(t)

	if len(order) < minLadderSteps {
		t.Fatalf(
			"found only %d validator calls in Config.%s, expected at least %d; "+
				"the AST walk is broken and this check would pass vacuously",
			len(order), validatorLadder, minLadderSteps,
		)
	}

	if len(walks) < minBindingWalks {
		t.Fatalf(
			"found only %d validators going through %s, expected at least %d; the "+
				"AST walk is broken and this check would pass vacuously",
			len(walks), bindingWalk, minBindingWalks,
		)
	}

	unwired := slices.DeleteFunc(slices.Sorted(maps.Keys(walks)), func(name string) bool {
		return slices.Contains(order, name)
	})
	if len(unwired) > 0 {
		t.Fatalf(
			"%v go through %s but Config.%s never calls them, so there is no "+
				"position for them to hold; TestValidatorLadder "+
				"is the check that answers for that",
			unwired, bindingWalk, validatorLadder,
		)
	}

	// Count from the first walk. A window from the end would shift if the
	// ladder called a validator twice.
	firstWalk := slices.IndexFunc(order, func(name string) bool { return walks[name] })

	for _, name := range order[firstWalk+1:] {
		if walks[name] {
			continue
		}

		t.Errorf(
			"Config.%s runs after a validator that reads every binding in the file "+
				"through %s, so the whole-configuration walks no longer close "+
				"Config.%s; move it above them, or the walks report faults against "+
				"tables the validator that owns them has not read yet",
			name, bindingWalk, validatorLadder,
		)
	}
}

// Reflection can't tell a deliberate zero from a forgotten one, so this reads
// the source.
func TestSchemaFieldDefaults(t *testing.T) {
	missing := undefaultedSchemaFields(t)

	for _, key := range slices.Sorted(maps.Keys(missing)) {
		// Rule 3, named. Rules 1 and 2 are structural and already applied.
		if _, exempt := exemptedDefaults[key]; exempt {
			continue
		}

		field := missing[key]

		t.Errorf(
			"%s is assigned by name at %d of the %d places %s() builds a %s, so "+
				"config option %q takes Go's zero value by omission; assign it at "+
				"each one, even where the value assigned is that same zero — a zero "+
				"nobody wrote cannot be told from a forgotten one",
			key, field.setAt, field.sites, defaultsBuilder, field.owner, field.path,
		)
	}
}

func TestConfigDefaultExemptions(t *testing.T) {
	missing := undefaultedSchemaFields(t)

	for key, reason := range exemptedDefaults {
		if _, needed := missing[key]; !needed {
			t.Errorf(
				"exemptedDefaults names %s, which is no longer a schema field without "+
					"a default; drop the entry (%s)",
				key, reason,
			)
		}
	}
}

// undefaultedField is a schema field the shared defaults leave unstated. sites
// counts literals of the owning struct in the builder, setAt how many name the
// field.
type undefaultedField struct {
	schemaField

	setAt int
	sites int
}

// undefaultedSchemaFields returns each schema field not assigned by name at
// every literal of its struct, keyed Type.Field. A struct used at five TOML
// paths reports once, with one path kept for the message.
func undefaultedSchemaFields(t *testing.T) map[string]undefaultedField {
	t.Helper()

	schema := reflectConfigSchema(t)
	sites := defaultLiteralSites(t)

	if len(schema.fields) < minSchemaFields {
		t.Fatalf(
			"reflected only %d schema fields, expected at least %d; the walk is "+
				"broken and this check would pass vacuously",
			len(schema.fields), minSchemaFields,
		)
	}

	missing := make(map[string]undefaultedField)

	for _, field := range schema.fields {
		// Rules 1 and 2, structural, applied during the reflection walk.
		if field.exemption != "" {
			continue
		}

		literals := sites[field.owner]

		setAt := 0

		for _, fields := range literals {
			if fields[field.name] {
				setAt++
			}
		}

		if len(literals) > 0 && setAt == len(literals) {
			continue
		}

		key := field.owner + "." + field.name
		if _, seen := missing[key]; !seen {
			missing[key] = undefaultedField{
				schemaField: field,
				setAt:       setAt,
				sites:       len(literals),
			}
		}
	}

	return missing
}

// declaredConfigValidators returns the Validate* methods declared on *Config
// across the config package, sorted so failures read in a stable order.
func declaredConfigValidators(t *testing.T) []string {
	t.Helper()

	return configMethodsWithPrefix(t, validatorPrefix)
}

// validatorsCalledByLadder returns the Validate* methods the ladder calls on
// its receiver.
func validatorsCalledByLadder(t *testing.T) map[string]bool {
	t.Helper()

	return configMethodsCalledBy(t, validatorLadder, validatorPrefix)
}

// ladderCallOrder returns the validators the ladder calls on its receiver, in
// source order.
func ladderCallOrder(t *testing.T) []string {
	t.Helper()

	return configMethodCallOrder(t, validatorLadder, validatorPrefix)
}

// validatorsWalkingBindings returns the ladder steps (entry points excluded)
// that call the binding walk directly. A call through a helper is missed.
func validatorsWalkingBindings(t *testing.T) map[string]bool {
	t.Helper()

	// Fails on a renamed walk, so validators can't all look walk free.
	configMethodDecl(t, bindingWalk)

	walks := make(map[string]bool)

	for _, name := range declaredConfigValidators(t) {
		if _, isEntryPoint := ladderEntryPoints[name]; isEntryPoint {
			continue
		}

		if methodCalls(t, configMethodDecl(t, name), bindingWalk) {
			walks[name] = true
		}
	}

	return walks
}

// configMethodsWithPrefix returns the methods on *Config starting with prefix,
// sorted. The validator ladder and the derivation chain have no registry, so
// the prefix is how their steps are found.
func configMethodsWithPrefix(t *testing.T, prefix string) []string {
	t.Helper()

	var names []string

	for _, file := range parsedConfigPackage(t) {
		for _, decl := range file.Decls {
			funcDecl, isFunc := decl.(*ast.FuncDecl)
			if !isFunc || !isConfigMethod(funcDecl) {
				continue
			}

			if strings.HasPrefix(funcDecl.Name.Name, prefix) {
				names = append(names, funcDecl.Name.Name)
			}
		}
	}

	slices.Sort(names)

	return names
}

// configMethodsCalledBy returns the prefixed methods that the given Config
// method calls on its receiver.
func configMethodsCalledBy(t *testing.T, method, prefix string) map[string]bool {
	t.Helper()

	called := make(map[string]bool)

	for _, name := range configMethodCallOrder(t, method, prefix) {
		called[name] = true
	}

	return called
}

// configMethodCallOrder is the same in source order. configMethodsCalledBy
// derives from it so the two can't disagree.
func configMethodCallOrder(t *testing.T, method, prefix string) []string {
	t.Helper()

	decl := configMethodDecl(t, method)
	receiver := receiverName(decl)

	var order []string

	ast.Inspect(decl.Body, func(node ast.Node) bool {
		name := methodCallOnReceiver(node, receiver)
		if strings.HasPrefix(name, prefix) {
			order = append(order, name)
		}

		return true
	})

	return order
}

// writesToTheConfig reports whether a method's signature leaves it nowhere to
// put its answer but the receiver.
func writesToTheConfig(decl *ast.FuncDecl) bool {
	takesNothing := decl.Type.Params == nil || len(decl.Type.Params.List) == 0
	returnsNothing := decl.Type.Results == nil || len(decl.Type.Results.List) == 0

	return takesNothing && returnsNothing
}

// methodCalls reports whether a method calls another one on its receiver.
func methodCalls(t *testing.T, decl *ast.FuncDecl, method string) bool {
	t.Helper()

	receiver := receiverName(decl)
	found := false

	ast.Inspect(decl.Body, func(node ast.Node) bool {
		if methodCallOnReceiver(node, receiver) == method {
			found = true
		}

		return !found
	})

	return found
}

// methodCallOnReceiver returns the method a node calls on the given receiver,
// or "" when the node is not such a call.
func methodCallOnReceiver(node ast.Node, receiver string) string {
	call, isCall := node.(*ast.CallExpr)
	if !isCall {
		return ""
	}

	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector {
		return ""
	}

	ident, isIdent := selector.X.(*ast.Ident)
	if !isIdent || ident.Name != receiver {
		return ""
	}

	return selector.Sel.Name
}

// isConfigMethod reports whether a declaration is a method on Config, pointer
// receiver or not.
func isConfigMethod(decl *ast.FuncDecl) bool {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return false
	}

	return receiverTypeName(decl.Recv.List[0].Type) == "Config"
}

// receiverName is the identifier a method refers to its receiver by.
func receiverName(decl *ast.FuncDecl) string {
	if decl.Recv == nil || len(decl.Recv.List) == 0 || len(decl.Recv.List[0].Names) == 0 {
		return ""
	}

	return decl.Recv.List[0].Names[0].Name
}

// configMethodDecl returns the Config method with the given name and fails if
// it's gone. It checks the receiver since Color also has a Validate.
func configMethodDecl(t *testing.T, name string) *ast.FuncDecl {
	t.Helper()

	for _, file := range parsedConfigPackage(t) {
		for _, decl := range file.Decls {
			funcDecl, isFunc := decl.(*ast.FuncDecl)
			if isFunc && isConfigMethod(funcDecl) && funcDecl.Name.Name == name {
				return funcDecl
			}
		}
	}

	t.Fatalf(
		"internal/config declares no Config.%s; it was renamed or removed, and "+
			"the guardrail that reads it now checks nothing",
		name,
	)

	return nil
}

// defaultLiteralSites returns, for each schema struct, one set of field names
// per composite literal in newDefaultConfig() and the plain calls it makes.
// applyPlatformDefaults() isn't followed, since a field only a platform sets
// has no shared default.
func defaultLiteralSites(t *testing.T) map[string][]map[string]bool {
	t.Helper()

	files := parsedConfigPackage(t)

	declarations := make(map[string]*ast.FuncDecl)

	for _, file := range files {
		for _, decl := range file.Decls {
			funcDecl, isFunc := decl.(*ast.FuncDecl)
			if isFunc && funcDecl.Recv == nil {
				declarations[funcDecl.Name.Name] = funcDecl
			}
		}
	}

	sites := make(map[string][]map[string]bool)
	visited := make(map[string]bool)

	var walk func(name string)

	walk = func(name string) {
		decl, declared := declarations[name]
		if !declared || visited[name] {
			return
		}

		visited[name] = true

		ast.Inspect(decl.Body, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.CompositeLit:
				recordLiteralSite(typed, sites)
			case *ast.CallExpr:
				if callee, isIdent := typed.Fun.(*ast.Ident); isIdent {
					walk(callee.Name)
				}
			}

			return true
		})
	}

	walk(defaultsBuilder)

	if len(sites) == 0 {
		t.Fatalf(
			"found no struct literals under %s(); the AST walk is broken",
			defaultsBuilder,
		)
	}

	return sites
}

// recordLiteralSite notes the fields one keyed literal of a named struct sets.
// A generic instance (PerPlatform[string]) is recorded under reflect's name for
// it. Other literals are skipped, and their fields then look undefaulted.
func recordLiteralSite(lit *ast.CompositeLit, sites map[string][]map[string]bool) {
	var name string

	switch typ := lit.Type.(type) {
	case *ast.Ident:
		name = typ.Name
	case *ast.IndexExpr:
		name = types.ExprString(typ)
	default:
		return
	}

	fields := make(map[string]bool)

	for _, element := range lit.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		if !isPair {
			continue
		}

		if key, isKey := pair.Key.(*ast.Ident); isKey {
			fields[key.Name] = true
		}
	}

	sites[name] = append(sites[name], fields)
}

// parsedConfigPackage parses the non-test Go files in internal/config,
// ignoring build tags. A platform only Validate* method must still be in the
// shared ladder.
func parsedConfigPackage(t *testing.T) []*ast.File {
	t.Helper()

	return parsedGoFiles(t, filepath.Join(findRepoRoot(t), "internal", "config"))
}
