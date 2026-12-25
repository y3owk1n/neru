package flagref_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/flagref"
)

// page is shaped like the real target. Prose, a region to fill, more prose.
const page = "# CLI Reference\n\nBefore.\n\n" +
	flagref.BeginMarker + "\n\nstale\n\n" + flagref.EndMarker + "\n\nAfter.\n"

func TestRegion_RoundTrip(t *testing.T) {
	t.Parallel()

	updated, err := flagref.Rewrite(page)
	if err != nil {
		t.Fatalf("Rewrite() error = %v", err)
	}

	region, err := flagref.Region(updated)
	if err != nil {
		t.Fatalf("Region() error = %v", err)
	}

	if !strings.Contains(region, flagref.Table()) {
		t.Error("Region() did not read back the table Rewrite() wrote")
	}

	if strings.Contains(region, "Before.") || strings.Contains(region, "After.") {
		t.Errorf("Region() reached outside the markers: %q", region)
	}
}

func TestRewrite_OnlyRegion(t *testing.T) {
	t.Parallel()

	updated, err := flagref.Rewrite(page)
	if err != nil {
		t.Fatalf("Rewrite() error = %v", err)
	}

	if strings.Contains(updated, "stale") {
		t.Error("the previous contents of the region survived")
	}

	for _, kept := range []string{"# CLI Reference", "Before.", "After."} {
		if !strings.Contains(updated, kept) {
			t.Errorf("Rewrite() dropped %q from outside the region", kept)
		}
	}

	if !strings.Contains(updated, flagref.Table()) {
		t.Error("Rewrite() did not write the table into the region")
	}

	twice, err := flagref.Rewrite(updated)
	if err != nil {
		t.Fatalf("Rewrite() error on the second pass = %v", err)
	}

	if twice != updated {
		t.Error("Rewrite() changed an already-current page")
	}
}

func TestRewrite_NoRegion(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"no markers at all": "# CLI Reference\n\nNothing to fill.\n",
		"never closed":      "# CLI Reference\n\n" + flagref.BeginMarker + "\n",
		"closed first":      flagref.EndMarker + "\n" + flagref.BeginMarker + "\n",
	}

	for name, document := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := flagref.Rewrite(document)
			if err == nil {
				t.Fatal("Rewrite() accepted a page with no region to write into")
			}

			if !derrors.IsCode(err, derrors.CodeInvalidInput) {
				t.Errorf("Rewrite() error = %v, want invalid input", err)
			}

			_, regionErr := flagref.Region(document)
			if regionErr == nil {
				t.Error("Region() read a region out of a page that has none")
			}
		})
	}
}

func TestTable_FlagHeadings(t *testing.T) {
	t.Parallel()

	table := flagref.Table()

	for _, descriptor := range modecmd.All() {
		heading := "#### `" + descriptor.Name().Long() + "`\n"
		if strings.Count(table, heading) != 1 {
			t.Errorf(
				"%s does not have exactly one heading in the reference",
				descriptor.Name().Long(),
			)
		}
	}
}
