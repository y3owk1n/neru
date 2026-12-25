package manager_test

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
)

// measureEightPerRune measures each character as eight points wide.
func measureEightPerRune(text, _ string, _ float64, _ bool) int { return 8 * len([]rune(text)) }

func TestLayoutVim_StatusBarBottom(t *testing.T) {
	ops := manager.LayoutVim(manager.VimScene{
		Region: image.Rect(100, 100, 900, 700),
		Mode:   "NORMAL",
	}, manager.VimStyle{FontSize: 10}, measureEightPerRune)

	if len(ops) == 0 || ops[0].Kind != manager.VimOpRect {
		t.Fatalf("ops = %v, want the bar first", ops)
	}

	bar := ops[0].Bounds
	if bar.Max.Y != 700 || bar.Min.X != 100 || bar.Max.X != 900 {
		t.Fatalf("status bar = %v, want the region's width along its bottom edge", bar)
	}

	for _, op := range ops {
		if !op.Bounds.In(bar) {
			t.Fatalf("%v at %v falls outside the bar %v", op.Kind, op.Bounds, bar)
		}
	}
}

func TestLayoutVim_ModeChip(t *testing.T) {
	style := manager.VimStyle{
		FontSize:        10,
		StatusTextColor: "#111111",
		ModeColor:       "#2222AA",
		VisualModeColor: "#AA22AA",
		OnModeColor:     "#FFFFFF",
		Badge:           manager.VimBadge{Border: "#3333CC"},
	}

	for _, scenario := range []struct {
		mode               string
		kind               manager.VimModeKind
		fill, border, text uint32
	}{
		{"NORMAL", manager.VimModeNormal, 0xFF2222AA, 0, 0xFFFFFFFF},
		{"VISUAL", manager.VimModeVisual, 0xFFAA22AA, 0, 0xFFFFFFFF},
		{"COMMAND", manager.VimModeOther, 0, 0xFF3333CC, 0xFF111111},
	} {
		t.Run(scenario.mode, func(t *testing.T) {
			ops := manager.LayoutVim(manager.VimScene{
				Region:   image.Rect(0, 0, 800, 600),
				Mode:     scenario.mode,
				ModeKind: scenario.kind,
			}, style, measureEightPerRune)

			chip := slices.IndexFunc(ops, func(op manager.VimOp) bool {
				return op.Kind == manager.VimOpRoundedRect
			})
			if chip < 0 || chip+1 >= len(ops) || ops[chip+1].Text != scenario.mode {
				t.Fatalf("ops = %v, want a chip lettered %s", ops, scenario.mode)
			}

			if ops[chip].Fill != scenario.fill || ops[chip].Border != scenario.border ||
				ops[chip+1].Fill != scenario.text {
				t.Fatalf(
					"chip fill %#x border %#x text %#x, want %#x %#x %#x",
					ops[chip].Fill, ops[chip].Border, ops[chip+1].Fill,
					scenario.fill, scenario.border, scenario.text,
				)
			}
		})
	}
}

func TestLayoutVim_StatusClipsRight(t *testing.T) {
	long := strings.Repeat("substitute ", 10) + "end"

	for _, scenario := range []struct {
		name  string
		typed bool
		keeps func(string) bool
	}{
		{"message keeps its start", false, func(shown string) bool {
			return strings.HasPrefix(shown, "substitute") && strings.HasSuffix(shown, "…")
		}},
		{"typed line keeps its end", true, func(shown string) bool {
			return strings.HasPrefix(shown, "…") && strings.HasSuffix(shown, "end")
		}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ops := manager.LayoutVim(manager.VimScene{
				Region:      image.Rect(0, 0, 400, 300),
				Mode:        "COMMAND",
				ModeKind:    manager.VimModeOther,
				Status:      long,
				StatusRight: "[1/3]",
				StatusTyped: scenario.typed,
			}, manager.VimStyle{FontSize: 10}, measureEightPerRune)

			var status, right *manager.VimOp

			for index := range ops {
				switch {
				case ops[index].Text == "[1/3]":
					right = &ops[index]
				case strings.Contains(ops[index].Text, "substitute"):
					status = &ops[index]
				}
			}

			if right == nil || right.Bounds.Max.X > 400 {
				t.Fatalf("right status = %v, want it inside the bar's right end", right)
			}

			if status == nil || !scenario.keeps(status.Text) ||
				status.Bounds.Max.X >= right.Bounds.Min.X {
				t.Fatalf("status = %v, want it cut before %v", status, right.Bounds)
			}
		})
	}
}

func TestLayoutVim_JumpLabels(t *testing.T) {
	char := image.Rect(300, 200, 308, 216)
	ops := manager.LayoutVim(manager.VimScene{
		Labels: []manager.VimLabel{{Text: "a", Bounds: char}},
	}, manager.VimStyle{
		FontSize:        13,
		MatchColor:      "#0B2377",
		StatusTextColor: "#17327A",
		Badge: manager.VimBadge{
			FontSize: 10, FontFamily: "Hint Face", Background: "#EEF2FF",
			Text: "#17327A", Border: "#465FBC", BorderWidth: 1,
			PaddingX: 6, PaddingY: 4, BorderRadius: -1,
		},
	}, measureEightPerRune)

	if len(ops) != 2 || ops[0].Kind != manager.VimOpRoundedRect ||
		ops[1].Kind != manager.VimOpText {
		t.Fatalf("ops = %v, want one badge and its text", ops)
	}

	box, text := ops[0], ops[1]
	if box.Fill != 0xFFEEF2FF || box.Border != 0xFF465FBC || box.LineWidth != 1 {
		t.Fatalf(
			"badge fill %#x border %#x width %v, want the hint badge's",
			box.Fill,
			box.Border,
			box.LineWidth,
		)
	}

	if text.Fill != 0xFF17327A || text.Family != "Hint Face" || text.FontSize != 10 || !text.Bold {
		t.Fatalf("label text = %+v, want the hint badge's bold face and color", text)
	}

	if box.Bounds.Dx() != 8+2*6 {
		t.Fatalf("badge is %d wide, want the label's 8 plus the hint padding", box.Bounds.Dx())
	}

	// A 10 pt line is 12 high. The 1.2x line height matches macOS at 11 and 13 pt.
	if box.Bounds.Dy() != 12+2*4 {
		t.Fatalf("badge is %d high, want a 10 pt line's 12 plus the hint padding", box.Bounds.Dy())
	}

	center := char.Min.Add(char.Size().Div(2))
	if got := box.Bounds.Min.Add(
		box.Bounds.Size().Div(2),
	); got.Sub(center).X > 1 ||
		got.Sub(center).Y > 1 {
		t.Fatalf("badge centered at %v, want it on the character's center %v", got, center)
	}
}

// A badge corner is in pixels and never past half the badge, so a pill radius
// stays a pill at any scale.
func TestLayoutVim_BadgeRadius(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		configured int
		scale      float64
		// want is the corner in pixels, 0 for half the badge's shorter side.
		want float64
	}{
		{name: "pill at 1x", configured: 100, scale: 1},
		{name: "pill at 2x", configured: 100, scale: 2},
		{name: "auto at 2x caps at 6 points", configured: -1, scale: 2, want: 12},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			style := manager.ScaleVimStyle(manager.VimStyle{
				FontSize: 13,
				Badge: manager.VimBadge{
					FontSize: 10, PaddingX: 6, PaddingY: 4,
					BorderRadius: testCase.configured,
				},
			}, testCase.scale)

			ops := manager.LayoutVim(manager.VimScene{
				Labels: []manager.VimLabel{{Text: "a", Bounds: image.Rect(300, 200, 308, 216)}},
			}, style, measureEightPerRune)

			box := ops[0]

			want := testCase.want
			if want == 0 {
				want = float64(min(box.Bounds.Dx(), box.Bounds.Dy())) / 2
			}

			if box.Radius != want {
				t.Errorf("badge corner = %v px on a %v badge, want %v",
					box.Radius, box.Bounds.Size(), want)
			}
		})
	}
}

func TestLayoutVim_LensPlacement(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		cursor image.Rectangle
		above  bool
	}{
		{"room above", image.Rect(200, 300, 208, 316), true},
		{"top of the screen", image.Rect(200, 2, 208, 18), false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ops := manager.LayoutVim(manager.VimScene{
				Cursor: scenario.cursor,
				Lens:   [3]string{"wo", "r", "d"},
			}, manager.VimStyle{
				FontSize: 10,
				Badge:    manager.VimBadge{FontSize: 10, PaddingX: 4, PaddingY: 4},
			}, measureEightPerRune)

			var lens image.Rectangle
			for _, op := range ops {
				if op.Kind == manager.VimOpRoundedRect {
					lens = op.Bounds
				}
			}

			if scenario.above && lens.Max.Y > scenario.cursor.Min.Y ||
				!scenario.above && lens.Min.Y < scenario.cursor.Max.Y {
				t.Fatalf(
					"lens = %v for cursor %v, want it above: %v",
					lens,
					scenario.cursor,
					scenario.above,
				)
			}

			if lens.Dx() != 4*8+2*4 {
				t.Fatalf("lens is %d wide, want the word's 32 plus padding", lens.Dx())
			}
		})
	}
}

func TestLayoutVim_NoticeTitleDetail(t *testing.T) {
	ops := manager.LayoutVim(manager.VimScene{
		Region: image.Rect(0, 0, 1000, 800),
		Notice: "Preparing\nFirst time only",
	}, manager.VimStyle{FontSize: 10}, measureEightPerRune)

	var texts []manager.VimOp
	for _, op := range ops {
		if op.Kind == manager.VimOpText {
			texts = append(texts, op)
		}
	}

	if len(texts) != 2 || texts[0].Text != "Preparing" || !texts[0].Bold ||
		texts[1].Text != "First time only" {
		t.Fatalf("notice texts = %v, want a bold title then the detail", texts)
	}

	if texts[1].Bounds.Min.Y < texts[0].Bounds.Max.Y {
		t.Fatalf("detail at %v overlaps the title at %v", texts[1].Bounds, texts[0].Bounds)
	}
}

func TestLayoutVim_NoticeSpinner(t *testing.T) {
	const maxTurn = 64

	spinner := func(step int) []image.Rectangle {
		ops := manager.LayoutVim(manager.VimScene{
			Region: image.Rect(0, 0, 1000, 800),
			Notice: "Reading the screen",
			Spin:   step,
		}, manager.VimStyle{FontSize: 10, ModeColor: "#336699"}, measureEightPerRune)

		var dots []image.Rectangle

		for _, drawn := range ops {
			if drawn.Kind == manager.VimOpRoundedRect &&
				drawn.Bounds.Dx() == drawn.Bounds.Dy() &&
				drawn.Radius*2 == float64(drawn.Bounds.Dx()) {
				dots = append(dots, drawn.Bounds)
			}
		}

		return dots
	}

	first := spinner(0)
	if len(first) < 2 {
		t.Fatalf("the notice drew %d spinner dots, want an arc of them", len(first))
	}

	if slices.Equal(spinner(1), first) {
		t.Fatalf("the spinner drew the same dots at step 0 and step 1: %v", first)
	}

	for step := 2; step <= maxTurn; step++ {
		if slices.Equal(spinner(step), first) {
			return
		}
	}

	t.Fatalf("the spinner never came back to its first step within %d steps", maxTurn)
}

// The gaps are points like the fonts, so a scaled style keeps macOS's
// proportions.
func TestLayoutVim_Scale(t *testing.T) {
	t.Parallel()

	container := image.Rect(100, 100, 300, 140)
	scene := manager.VimScene{
		Region:    image.Rect(0, 0, 1000, 700),
		Container: container,
		Matches:   []image.Rectangle{image.Rect(120, 110, 160, 126)},
		Current:   -1,
		Mode:      "INSERT",
	}
	style := manager.VimStyle{
		FontSize:              13,
		ContainerColor:        "#465FBC",
		MatchColor:            "#0B2377",
		StatusBackgroundColor: "#0B1240",
		ModeColor:             "#6C7FD8",
	}

	tests := []struct {
		name          string
		scale         float64
		wantContainer image.Rectangle
		wantRadius    float64
		wantChipInset int
		wantUnderline int
	}{
		{
			name: "scale 1", scale: 1,
			wantContainer: image.Rect(94, 96, 306, 144), wantRadius: 6,
			wantChipInset: 3, wantUnderline: 2,
		},
		{
			name: "scale 1.5", scale: 1.5,
			wantContainer: image.Rect(91, 94, 309, 146), wantRadius: 9,
			wantChipInset: 5, wantUnderline: 3,
		},
		{
			name: "scale 2", scale: 2,
			wantContainer: image.Rect(88, 92, 312, 148), wantRadius: 12,
			wantChipInset: 6, wantUnderline: 4,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			scaled := manager.ScaleVimStyle(style, testCase.scale)
			ops := manager.LayoutVim(scene, scaled, measureEightPerRune)
			bar := manager.VimStatusBar(scene.Region, scaled)

			var (
				outline, chip, underline image.Rectangle
				radius                   float64
			)

			for _, vimOp := range ops {
				switch {
				case vimOp.Kind == manager.VimOpRoundedRect && vimOp.Border == 0xFF465FBC:
					outline, radius = vimOp.Bounds, vimOp.Radius
				case vimOp.Fill == 0xFF6C7FD8:
					chip = vimOp.Bounds
				case vimOp.Fill == 0xFF0B2377:
					underline = vimOp.Bounds
				}
			}

			if outline != testCase.wantContainer {
				t.Errorf("container outline = %v, want %v", outline, testCase.wantContainer)
			}

			if radius != testCase.wantRadius {
				t.Errorf("container corner = %v px, want %v", radius, testCase.wantRadius)
			}

			if got := chip.Min.Y - bar.Min.Y; got != testCase.wantChipInset {
				t.Errorf(
					"mode chip sits %d below the bar's top, want %d",
					got,
					testCase.wantChipInset,
				)
			}

			if got := underline.Dy(); got != testCase.wantUnderline {
				t.Errorf("match underline is %d tall, want %d", got, testCase.wantUnderline)
			}
		})
	}
}

// Selections, the current match and the pending cursor have 2 pt corners, as
// macOS draws them. The cursor's fill and bar stay square.
func TestLayoutVim_MarkCorners(t *testing.T) {
	selection := image.Rect(100, 100, 140, 116)
	match := image.Rect(200, 100, 230, 116)
	cursor := image.Rect(300, 100, 308, 116)
	outset := cursor.Inset(-2)

	for _, test := range []struct {
		name    string
		pending bool
		bounds  image.Rectangle
		kind    manager.VimOpKind
		radius  float64
	}{
		{name: "selection", bounds: selection, kind: manager.VimOpRoundedRect, radius: 4},
		{name: "current match", bounds: match, kind: manager.VimOpRoundedRect, radius: 4},
		{name: "pending cursor", pending: true, bounds: outset, kind: manager.VimOpRoundedRect, radius: 4},
		{name: "cursor fill", bounds: outset, kind: manager.VimOpRect},
	} {
		t.Run(test.name, func(t *testing.T) {
			ops := manager.LayoutVim(manager.VimScene{
				Selection: []image.Rectangle{selection},
				Matches:   []image.Rectangle{match},
				Cursor:    cursor,
				Pending:   test.pending,
			}, manager.VimStyle{
				FontSize: 13, Scale: 2, SelectionColor: "#334455",
				MatchColor: "#AA5500", CursorColor: "#00AA55",
			}, measureEightPerRune)

			found := slices.IndexFunc(
				ops,
				func(op manager.VimOp) bool { return op.Bounds == test.bounds },
			)
			if found < 0 {
				t.Fatalf("ops = %v, want one at %v", ops, test.bounds)
			}

			if op := ops[found]; op.Kind != test.kind || op.Radius != test.radius {
				t.Fatalf("op at %v is kind %v radius %v, want %v radius %v",
					test.bounds, op.Kind, op.Radius, test.kind, test.radius)
			}
		})
	}
}
