package architecture_test

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// firstHourADR is cited when a listed recipe lacks a `[doc('…')]` summary.
// Without one, `just` lists the last comment line above the recipe, often the
// tail of a rationale paragraph.
const firstHourADR = "docs/adr/0012-the-first-hour-must-not-lie.md"

// maxSummaryColumns is the widest summary text a recipe may declare. The
// limit applies to the text alone. Longer rationale goes in the comment above
// the recipe.
const maxSummaryColumns = 80

// minListedRecipes catches a broken parser that finds too few recipes.
const minListedRecipes = 40

// docAttributePattern captures a `[doc('…')]` attribute's text in either
// quoting. Single quotes are raw and can't hold an apostrophe, so double quotes
// are allowed too. An escape's backslash counts toward the width.
var docAttributePattern = regexp.MustCompile(
	`\bdoc\(\s*(?:'([^']*)'|"((?:[^"\\]|\\.)*)")\s*\)`,
)

// privateAttributePattern matches the `[private]` attribute, which hides a
// recipe from `just --list`, as a whole word in an attribute list.
var privateAttributePattern = regexp.MustCompile(`[\[,]\s*private\s*[,\]]`)

func TestRecipeSummaries(t *testing.T) {
	recipes := parseJustfile(t)

	listed := 0

	for _, name := range slices.Sorted(maps.Keys(recipes)) {
		if !recipeIsListed(name, recipes[name]) {
			continue
		}

		listed++

		summary, declared := recipeSummary(recipes[name])

		fault := summaryFault(summary, declared)
		if fault == "" {
			continue
		}

		t.Errorf(
			"the %s recipe in %s %s; declare a one-line [doc('…')] summary of "+
				"what the recipe does on every recipe `just --list` shows, and "+
				"leave the comment block above it alone (%s)",
			name, justfileName, fault, firstHourADR,
		)
	}

	assertWalkedAtLeast(t, "recipes `just --list` shows", listed, minListedRecipes)
}

// recipeIsListed reports whether `just --list` shows the recipe. A leading
// `_` or `[private]` hides it.
func recipeIsListed(name string, recipe justRecipe) bool {
	if strings.HasPrefix(name, "_") {
		return false
	}

	return !privateAttributePattern.MatchString(recipe.attributes)
}

// recipeSummary returns the text of the recipe's `[doc('…')]` attribute and
// whether it has one. A missing and an empty attribute fail differently.
func recipeSummary(recipe justRecipe) (string, bool) {
	match := docAttributePattern.FindStringSubmatch(recipe.attributes)
	if match == nil {
		return "", false
	}

	// One of the two quotings matched. The other capture is empty.
	return match[1] + match[2], true
}

// summaryFault returns why a summary fails, worded for the failure message, or
// "" when it passes.
func summaryFault(summary string, declared bool) string {
	switch {
	case !declared:
		return "declares no [doc('…')] attribute, so `just --list` shows whatever " +
			"comment line happens to sit above it"
	case strings.TrimSpace(summary) == "":
		return "declares an empty summary, which lists as a bare `#`"
	case utf8.RuneCountInString(summary) > maxSummaryColumns:
		return "declares a summary of " +
			strconv.Itoa(utf8.RuneCountInString(summary)) +
			" columns, past the " + strconv.Itoa(maxSummaryColumns) +
			"-column line a summary has to fit"
	default:
		return ""
	}
}
