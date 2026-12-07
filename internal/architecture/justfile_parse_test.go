package architecture_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// justfileName is the justfile this shared parser reads as text, with no
// `just` binary (ADR 0011). readRepoFile and withoutComments live in
// foundation_slice_test.go.
const justfileName = "justfile"

// justRecipes is the justfile read as a graph, keyed by recipe name.
type justRecipes map[string]justRecipe

// justRecipe is one recipe's body, its attributes, and the recipes it runs
// (header dependencies plus `just <name>` calls in the body).
type justRecipe struct {
	body string
	runs []string
	// attributes is the `[…]` lines directly above the header, joined.
	attributes string
}

// mustFind returns a recipe, failing the test when the justfile has none by
// that name.
func (recipes justRecipes) mustFind(t *testing.T, name string) justRecipe {
	t.Helper()

	recipe, defined := recipes[name]
	if !defined {
		t.Fatalf("%s defines no %s recipe", justfileName, name)
	}

	return recipe
}

// reaches reports whether target runs when any of roots does.
func (recipes justRecipes) reaches(roots []string, target string) bool {
	seen := map[string]bool{}
	queue := slices.Clone(roots)

	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]

		if name == target {
			return true
		}

		if seen[name] {
			continue
		}

		seen[name] = true
		queue = append(queue, recipes[name].runs...)
	}

	return false
}

// invokedIn returns the recipes text calls with `just <name>`, keeping only
// defined names so prose like "Install just on Linux" doesn't match.
func (recipes justRecipes) invokedIn(text string) []string {
	var invoked []string

	for _, match := range justInvocationPattern.FindAllStringSubmatch(text, -1) {
		if _, defined := recipes[match[1]]; defined {
			invoked = append(invoked, match[1])
		}
	}

	return invoked
}

// justInvocationPattern matches a `just <recipe>` call.
var justInvocationPattern = regexp.MustCompile(`\bjust\s+([a-zA-Z_][a-zA-Z0-9_-]*)`)

// justHeaderLine splits a recipe header (`name PARAM…: dep…`) into its name
// and dependencies. A `name := value` assignment is not a header. The
// dependency list ends at a comment.
func justHeaderLine(line string) (string, []string, bool) {
	header, rest, found := strings.Cut(line, ":")
	if !found || strings.HasPrefix(rest, "=") {
		return "", nil, false
	}

	name, _, _ := strings.Cut(strings.TrimSpace(header), " ")
	if name == "" {
		return "", nil, false
	}

	listed, _, _ := strings.Cut(rest, "#")

	return name, strings.Fields(listed), true
}

// parseJustfile reads the justfile once and returns each recipe with its body
// and the recipes it runs.
func parseJustfile(t *testing.T) justRecipes {
	t.Helper()

	recipes := parseJustfileText(readRepoFile(t, justfileName))
	if len(recipes) == 0 {
		t.Fatalf("%s defines no recipes; the header match is broken", justfileName)
	}

	return recipes
}

// parseJustfileText is parseJustfile over given text, for fixture tests.
func parseJustfileText(text string) justRecipes {
	var (
		recipes = justRecipes{}
		bodies  = map[string][]string{}
		pending string
		current string
	)

	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\n")

		switch {
		// A blank line ends an attribute run. `just` wants attributes directly
		// above the header.
		case line == "":
			pending = ""
		case strings.HasPrefix(line, " "), strings.HasPrefix(line, "\t"):
			if current != "" {
				bodies[current] = append(bodies[current], line)
			}
		// A column one comment also ends an attribute run.
		case strings.HasPrefix(line, "#"):
			pending = ""
		case strings.HasPrefix(line, "["):
			pending += line + "\n"
		default:
			name, deps, isHeader := justHeaderLine(line)
			if !isHeader {
				current = ""
				pending = ""

				continue
			}

			current = name
			recipes[name] = justRecipe{runs: deps, attributes: pending}
			pending = ""
		}
	}

	for name, lines := range bodies {
		body := strings.Join(lines, "\n")

		recipe := recipes[name]
		recipe.body = body
		recipe.runs = append(recipe.runs, recipes.invokedIn(withoutComments(body))...)
		recipes[name] = recipe
	}

	return recipes
}
