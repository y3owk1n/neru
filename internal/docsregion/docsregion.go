// Package docsregion finds, reads and rewrites a generated region inside a
// hand-written docs page, such as the mode-flag table in
// docs/reference/cli.md. Each renderer supplies its markers and its table.
// See docs/adr/0007-a-shared-derivation-has-one-implementation.md.
package docsregion

import (
	"os"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Markers delimit one generated region. They name the command that writes it,
// so a reader knows hand edits get overwritten.
type Markers struct {
	Begin string
	End   string
	// What is the reference's name in errors, as in "document has no generated
	// <what> region".
	What string
}

// Rewrite returns the document with its generated region replaced by table.
// Text outside the markers is untouched. Errors if there's no region.
func (m Markers) Rewrite(document, table string) (string, error) {
	begin, end, err := m.bounds(document)
	if err != nil {
		return "", err
	}

	return document[:begin] + "\n\n" + table + "\n" + document[end:], nil
}

// Region returns what a document currently holds between the markers, for
// guardrails that report a page's contents.
func (m Markers) Region(document string) (string, error) {
	begin, end, err := m.bounds(document)
	if err != nil {
		return "", err
	}

	return document[begin:end], nil
}

// bounds locates the generated region: the offset just past the opening marker
// and the offset of the closing one.
func (m Markers) bounds(document string) (int, int, error) {
	begin := strings.Index(document, m.Begin)
	if begin < 0 {
		return 0, 0, derrors.Newf(
			derrors.CodeInvalidInput,
			"document has no generated %s region. Add the %q marker",
			m.What, m.Begin,
		)
	}

	end := strings.Index(document, m.End)
	if end < 0 {
		return 0, 0, derrors.Newf(
			derrors.CodeInvalidInput,
			"document has no closing %s marker. Add %q",
			m.What, m.End,
		)
	}

	begin += len(m.Begin)

	if end < begin {
		return 0, 0, derrors.Newf(
			derrors.CodeInvalidInput,
			"the %s markers are in the wrong order",
			m.What,
		)
	}

	return begin, end, nil
}

// Generate rewrites one page in place and returns a message saying what it
// did. Keeps the file's permissions.
func Generate(path string, rewrite func(string) (string, error)) (string, error) {
	contents, err := os.ReadFile(path) //nolint:gosec // the path is a build argument
	if err != nil {
		return "", derrors.Wrap(err, derrors.CodeInvalidInput, "read "+path)
	}

	updated, err := rewrite(string(contents))
	if err != nil {
		return "", err
	}

	if updated == string(contents) {
		return path + " is already up to date", nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return "", derrors.Wrap(err, derrors.CodeInvalidInput, "read the mode of "+path)
	}

	err = os.WriteFile(path, []byte(updated), info.Mode().Perm())
	if err != nil {
		return "", derrors.Wrap(err, derrors.CodeInvalidInput, "write "+path)
	}

	return "written to " + path, nil
}
