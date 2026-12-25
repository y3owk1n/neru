//go:build darwin

package native

import (
	"image"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native/darwin"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

func TestIsAdditionalMenuBarElement(t *testing.T) {
	tests := []struct {
		name string
		info *ElementInfo
		want bool
	}{
		{
			name: "allows menu bar container",
			info: elementInfo(string(element.RoleMenuBar), ""),
			want: true,
		},
		{
			name: "allows menu extras",
			info: elementInfo(string(element.RoleMenuBarItem), string(element.SubroleMenuExtra)),
			want: true,
		},
		{
			name: "rejects normal app menu bar items",
			info: elementInfo(string(element.RoleMenuBarItem), ""),
			want: false,
		},
		{
			name: "allows menu container",
			info: elementInfo(string(element.RoleMenu), ""),
			want: true,
		},
		{
			name: "allows menu items",
			info: elementInfo(string(element.RoleMenuItem), ""),
			want: true,
		},
		{
			name: "allows window hosting menu extras",
			info: elementInfo(string(element.RoleWindow), "AXDialog"),
			want: true,
		},
		{
			name: "allows group hosting menu extras",
			info: elementInfo(string(element.RoleGroup), "AXHostingView"),
			want: true,
		},
		{
			name: "rejects buttons",
			info: elementInfo(string(element.RoleButton), ""),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isAdditionalMenuBarElement(tt.info); got != tt.want {
				t.Fatalf("isAdditionalMenuBarElement() = %v, want %v", got, tt.want)
			}
		})
	}
}

// elementInfo builds the macOS attribute bundle the menu-bar filter reads.
func elementInfo(role, subrole string) *ElementInfo {
	info := darwin.NewElementInfo(role, subrole, "", image.Rectangle{})

	return &info
}

func TestFirstOfEachPlacement(t *testing.T) {
	clock := image.Rect(1807, 4, 1899, 26)
	extra := string(element.RoleMenuBarItem)

	info := func(title string, frame image.Rectangle) *ElementInfo {
		built := darwin.NewElementInfo(extra, string(element.SubroleMenuExtra), title, frame)

		return &built
	}

	tests := []struct {
		name  string
		items []*ElementInfo
		want  []string
	}{
		{
			name:  "one copy per desktop's menu bar",
			items: []*ElementInfo{info("Clock", clock), info("Clock", clock), info("Clock", clock)},
			want:  []string{"Clock"},
		},
		{
			name: "same label at another frame",
			items: []*ElementInfo{
				info("Wi-Fi", clock),
				info("Wi-Fi", image.Rect(1685, 4, 1707, 26)),
			},
			want: []string{"Wi-Fi", "Wi-Fi"},
		},
		{
			name:  "another label at the same frame",
			items: []*ElementInfo{info("Clock", clock), info("Battery", clock)},
			want:  []string{"Clock", "Battery"},
		},
		{
			name:  "no attributes",
			items: []*ElementInfo{nil, nil},
			want:  []string{"", ""},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kept := firstOfEachPlacement(
				test.items,
				func(info *ElementInfo) *ElementInfo { return info },
			)

			got := make([]string, 0, len(kept))
			for _, info := range kept {
				if info == nil {
					got = append(got, "")

					continue
				}

				got = append(got, info.Title())
			}

			if !slices.Equal(got, test.want) {
				t.Errorf("kept %q, want %q", got, test.want)
			}
		})
	}
}
