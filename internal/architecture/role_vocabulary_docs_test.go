package architecture_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/y3owk1n/neru/v2/internal/cli"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

func TestConfigDocsRoleVocabulary(t *testing.T) {
	docPath := filepath.Join(findRepoRoot(t), "docs", "reference", "configuration.md")

	contents, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("failed to read %s: %v", docPath, err)
	}

	rows := semanticRoleRows(t, string(contents))

	for _, mapping := range element.RoleVocabulary {
		// Only a table row counts. `button` and `link` also show up in prose.
		if !rows["`"+string(mapping.Semantic)+"`"] {
			t.Errorf(
				"semantic role %q has no row in the %s table of "+
					"docs/reference/configuration.md; add one",
				mapping.Semantic, semanticRolesHeading,
			)
		}
	}
}

// semanticRolesHeading opens the role table, which runs to the next heading.
const semanticRolesHeading = "#### Semantic roles"

// semanticRoleRows returns the first cell of every row in the semantic roles
// table, backticks included.
func semanticRoleRows(t *testing.T, doc string) map[string]bool {
	t.Helper()

	_, section, found := strings.Cut(doc, "\n"+semanticRolesHeading+"\n")
	if !found {
		t.Fatalf("docs/reference/configuration.md has no %q heading", semanticRolesHeading)
	}

	rows := map[string]bool{}

	for line := range strings.SplitSeq(section, "\n") {
		if strings.HasPrefix(line, "#") {
			break
		}

		cells := strings.Split(line, "|")
		if len(cells) < 3 {
			continue
		}

		rows[strings.TrimSpace(cells[1])] = true
	}

	return rows
}

// Elements report these in their subrole while the role stays generic.
func TestConfigDocsAXSubroles(t *testing.T) {
	docPath := filepath.Join(findRepoRoot(t), "docs", "reference", "configuration.md")

	contents, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("failed to read %s: %v", docPath, err)
	}

	doc := string(contents)

	for name := range element.AXSubroleNames {
		if !strings.Contains(doc, "`"+name+"` †") {
			t.Errorf(
				"docs/reference/configuration.md does not mark `%s` with the subrole footnote †",
				name,
			)
		}
	}
}

// axNativeName matches a native AX role name: "AX" followed by a capitalized
// word. Without the ax: prefix the resolver refuses it as
// RoleDiagnosticUnknownVocabulary.
var axNativeName = regexp.MustCompile(`\bAX[A-Z][A-Za-z]*`)

// bareAXNames returns the AX native names in text that lack the ax: prefix (a
// fatal config error). allowBacktickedMentions exempts names in backticks, as
// the role table in docs/reference/configuration.md writes them.
func bareAXNames(text string, allowBacktickedMentions bool) []string {
	var bare []string

	for _, match := range axNativeName.FindAllStringIndex(text, -1) {
		start, end := match[0], match[1]

		if start >= len("ax:") && text[start-len("ax:"):start] == "ax:" {
			continue
		}

		if allowBacktickedMentions &&
			start >= 1 && text[start-1] == '`' &&
			end < len(text) && text[end] == '`' {
			continue
		}

		bare = append(bare, text[start:end])
	}

	return bare
}

// reportBareAXNames fails the test once per bare AX name in text. subject
// says where the text came from.
func reportBareAXNames(t *testing.T, subject, text string, allowBacktickedMentions bool) {
	t.Helper()

	for _, name := range bareAXNames(text, allowBacktickedMentions) {
		t.Errorf(
			"%s says %s, a spelling the resolver refuses; "+
				"write a semantic role or prefix it with ax:",
			subject, name,
		)
	}
}

func TestConfigDocsCurrentRoles(t *testing.T) {
	repoRoot := findRepoRoot(t)

	docs := []string{
		filepath.Join(repoRoot, "docs", "reference", "configuration.md"),
		filepath.Join(repoRoot, "docs", "reference", "cli.md"),
		filepath.Join(repoRoot, "docs", "guide", "troubleshooting.md"),
		filepath.Join(repoRoot, "docs", "guide", "recipes.md"),
	}

	for _, path := range docs {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read %s: %v", path, err)
		}

		for line := range strings.SplitSeq(string(contents), "\n") {
			// Allowed when the line quotes the error a bare AX name produces.
			if strings.Contains(line, "unknown role") {
				continue
			}

			subject := filepath.Base(path) + ": " + strconv.Quote(strings.TrimSpace(line))
			reportBareAXNames(t, subject, line, true)
		}
	}
}

// Grammar usage sentences reach the help through flag usages, which
// TestModeCommands_MatchGrammar checks.
func TestCLIHelpCurrentRoles(t *testing.T) {
	for _, descriptor := range modecmd.All() {
		reportBareAXNames(t,
			"the value message for "+descriptor.Name().Long(), descriptor.ValueMessage(), false)
	}

	var walk func(*cobra.Command)

	walk = func(command *cobra.Command) {
		for surface, text := range map[string]string{
			"use":     command.Use,
			"short":   command.Short,
			"long":    command.Long,
			"example": command.Example,
		} {
			reportBareAXNames(t,
				"the "+surface+" help of "+strconv.Quote(command.CommandPath()),
				text, false)
		}

		command.Flags().VisitAll(func(flag *pflag.Flag) {
			reportBareAXNames(t,
				"the --"+flag.Name+" usage on "+strconv.Quote(command.CommandPath()),
				flag.Usage, false)
		})

		for _, child := range command.Commands() {
			walk(child)
		}
	}

	walk(cli.RootCmd)
}
