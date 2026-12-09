//go:build darwin

package darwin

import (
	"image"
	"testing"
)

func TestClipToWindow(t *testing.T) {
	t.Parallel()

	window := image.Rect(100, 100, 500, 400)

	tests := []struct {
		name  string
		frame image.Rectangle
		want  image.Rectangle
	}{
		{"inside", image.Rect(150, 150, 250, 200), image.Rect(150, 150, 250, 200)},
		{"past the right edge", image.Rect(400, 150, 700, 200), image.Rect(400, 150, 500, 200)},
		{"past the top edge", image.Rect(150, 50, 250, 150), image.Rect(150, 100, 250, 150)},
		{"no area", image.Rect(450, 150, 450, 200), image.Rect(450, 150, 450, 200)},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rootInfo := NewElementInfo("AXWindow", "", "", window)
			childInfo := NewElementInfo("AXButton", "", "", testCase.frame)
			root := &TreeNode{info: &rootInfo}
			root.children = []*TreeNode{{info: &childInfo, parent: root}}

			clipToWindow(root, window)

			if got := rectFromInfo(&childInfo); got != testCase.want {
				t.Errorf("frame = %v, want %v", got, testCase.want)
			}
		})
	}
}
