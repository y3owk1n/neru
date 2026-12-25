package accessibility_test

import (
	"context"
	"image"
	"slices"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// IDs of the fixed node set the filter cases run against.
const (
	idBigButton    = "big-button"
	idTinyButton   = "tiny-button"
	idBigLink      = "big-link"
	idWideFlatLink = "wide-flat-link"
	idAppKitTab    = "appkit-tab"
)

// filterTestNodes is the AX node set the filter cases run against. Each filter
// field singles out some node, and the constraints vary independently.
func filterTestNodes() []*accessibility.MockNode {
	return []*accessibility.MockNode{
		{
			MockID:        idBigButton,
			MockBounds:    image.Rect(0, 0, 100, 40),
			MockRole:      axButtonRole,
			MockTitle:     "Save",
			MockClickable: true,
		},
		{
			MockID:        idTinyButton,
			MockBounds:    image.Rect(0, 0, 4, 4),
			MockRole:      axButtonRole,
			MockTitle:     "x",
			MockClickable: true,
		},
		{
			MockID:         idBigLink,
			MockBounds:     image.Rect(0, 0, 200, 30),
			MockRole:       axLinkRole,
			MockTitle:      "Documentation",
			MockSearchText: "Apple Notes row",
			MockClickable:  true,
		},
		{
			MockID:        idWideFlatLink,
			MockBounds:    image.Rect(0, 0, 300, 4),
			MockRole:      axLinkRole,
			MockTitle:     "Divider",
			MockClickable: true,
		},
		{
			// AppKit reports a tab only through its subrole.
			MockID:        idAppKitTab,
			MockBounds:    image.Rect(0, 0, 80, 24),
			MockRole:      "AXRadioButton",
			MockSubrole:   "AXTabButton",
			MockTitle:     "General",
			MockClickable: true,
		},
	}
}

// newFilterAdapter builds an adapter whose frontmost window yields
// filterTestNodes, so ClickableElements runs the real collection and filter
// path.
func newFilterAdapter(t *testing.T) *accessibility.Adapter {
	t.Helper()

	window := &accessibility.MockWindow{}
	client := &accessibility.MockAXClient{
		MockPermissions:     true,
		MockFrontmostWindow: window,
		MockClickableNodes:  filterTestNodes(),
	}

	return accessibility.NewAdapter(zap.NewNop(), client, false)
}

// idsOf returns element IDs in the order the adapter produced them.
func idsOf(elements []*element.Element) []string {
	ids := make([]string, 0, len(elements))
	for _, el := range elements {
		ids = append(ids, string(el.ID()))
	}

	slices.Sort(ids)

	return ids
}

func TestAdapter_ClickableFilter(t *testing.T) {
	tests := []struct {
		name    string
		filter  ports.ElementFilter
		wantIDs []string
	}{
		{
			name:    "no constraints returns every clickable node",
			filter:  ports.ElementFilter{},
			wantIDs: []string{idAppKitTab, idBigButton, idBigLink, idTinyButton, idWideFlatLink},
		},
		{
			name: "MinSize drops nodes shorter or narrower than the minimum",
			filter: ports.ElementFilter{
				MinSize: image.Point{X: 10, Y: 10},
			},
			wantIDs: []string{idAppKitTab, idBigButton, idBigLink},
		},
		{
			name: "MinSize compares both axes, not area",
			filter: ports.ElementFilter{
				// wide-flat-link is 300x4. Its area beats 10x10 but it's
				// too short, so comparing areas would wrongly keep it.
				MinSize: image.Point{X: 10, Y: 10},
			},
			wantIDs: []string{idAppKitTab, idBigButton, idBigLink},
		},
		{
			name: "Roles acts as an allowlist",
			filter: ports.ElementFilter{
				Roles: []element.Role{element.RoleButton},
			},
			wantIDs: []string{idBigButton, idTinyButton},
		},
		{
			name: "ExcludeRoles removes the named roles",
			filter: ports.ElementFilter{
				ExcludeRoles: []element.Role{element.RoleLink},
			},
			wantIDs: []string{idAppKitTab, idBigButton, idTinyButton},
		},
		{
			name: "Roles matches a subrole",
			filter: ports.ElementFilter{
				Roles: []element.Role{element.Role("AXTabButton")},
			},
			wantIDs: []string{idAppKitTab},
		},
		{
			name: "ExcludeRoles matches a subrole",
			filter: ports.ElementFilter{
				ExcludeRoles: []element.Role{element.Role("AXTabButton")},
			},
			wantIDs: []string{idBigButton, idBigLink, idTinyButton, idWideFlatLink},
		},
		{
			name: "ExcludeRoles wins over Roles for the same role",
			filter: ports.ElementFilter{
				Roles:        []element.Role{element.RoleButton, element.RoleLink},
				ExcludeRoles: []element.Role{element.RoleLink},
			},
			wantIDs: []string{idBigButton, idTinyButton},
		},
		{
			name: "Roles and MinSize both apply",
			filter: ports.ElementFilter{
				Roles:   []element.Role{element.RoleButton},
				MinSize: image.Point{X: 10, Y: 10},
			},
			wantIDs: []string{idBigButton},
		},
		{
			name: "ValueContains matches a node's search text, ignoring case",
			filter: ports.ElementFilter{
				ValueContains: "NOTES",
			},
			wantIDs: []string{idBigLink},
		},
		{
			name: "a role that matches nothing yields no elements",
			filter: ports.ElementFilter{
				Roles: []element.Role{element.Role("AXCheckBox")},
			},
			wantIDs: []string{},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			adapter := newFilterAdapter(t)

			got, err := adapter.ClickableElements(context.Background(), testCase.filter)
			if err != nil {
				t.Fatalf("ClickableElements() error = %v, want nil", err)
			}

			if gotIDs := idsOf(got); !slices.Equal(gotIDs, testCase.wantIDs) {
				t.Errorf("ClickableElements() returned %v, want %v", gotIDs, testCase.wantIDs)
			}
		})
	}
}

func TestAdapter_ClickableAttributes(t *testing.T) {
	adapter := newFilterAdapter(t)

	got, err := adapter.ClickableElements(context.Background(), ports.ElementFilter{
		Roles: []element.Role{element.RoleButton},
		// Match exactly one node.
		MinSize: image.Point{X: 10, Y: 10},
	})
	if err != nil {
		t.Fatalf("ClickableElements() error = %v, want nil", err)
	}

	if len(got) != 1 {
		t.Fatalf("expected exactly one element, got %d (%v)", len(got), idsOf(got))
	}

	found := got[0]

	if found.ID() != element.ID(idBigButton) {
		t.Errorf("ID() = %q, want %q", found.ID(), idBigButton)
	}

	if want := image.Rect(0, 0, 100, 40); found.Bounds() != want {
		t.Errorf("Bounds() = %v, want %v", found.Bounds(), want)
	}

	if found.Role() != element.RoleButton {
		t.Errorf("Role() = %q, want %q", found.Role(), element.RoleButton)
	}

	if found.Title() != "Save" {
		t.Errorf("Title() = %q, want %q", found.Title(), "Save")
	}

	// Clicks target Center.
	if want := (image.Point{X: 50, Y: 20}); found.Center() != want {
		t.Errorf("Center() = %v, want %v", found.Center(), want)
	}
}

func TestAdapter_ClickableClientError(t *testing.T) {
	window := &accessibility.MockWindow{}
	client := &accessibility.MockAXClient{
		MockPermissions:       true,
		MockFrontmostWindow:   window,
		MockClickableNodesErr: errTestAccessibility,
	}

	adapter := accessibility.NewAdapter(zap.NewNop(), client, false)

	got, err := adapter.ClickableElements(context.Background(), ports.ElementFilter{})
	if err == nil {
		t.Fatalf(
			"ClickableElements() error = nil, want the client error; got %d elements",
			len(got),
		)
	}
}
