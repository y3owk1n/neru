package config_test

import (
	"math"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/motion"
)

// intBound describes an integer config field with an inclusive lower limit.
type intBound struct {
	// name is the TOML path, used only for failure messages.
	name string
	// set writes the field on a config.
	set func(*config.Config, int)
	// validate runs the validator for the field.
	validate func(*config.Config) error
	// minValid is the smallest accepted value.
	minValid int
	// maxValid is the largest accepted value, or 0 when unbounded above.
	maxValid int
	// enable turns on the field's feature. Several validators skip a disabled
	// feature.
	enable func(*config.Config)
}

// fontSizeBounds lists the font-size fields. They share the
// `< 1 || > maxFontSize` check.
func fontSizeBounds() []intBound {
	return []intBound{
		{
			name:     "hints.ui.font_size",
			set:      func(c *config.Config, v int) { c.Hints.UI.FontSize = v },
			validate: func(c *config.Config) error { return c.ValidateHints(nil) },
			minValid: 1, maxValid: math.MaxInt32,
		},
		{
			name:     "hints.search_input_ui.font_size",
			set:      func(c *config.Config, v int) { c.Hints.SearchInputUI.FontSize = v },
			validate: func(c *config.Config) error { return c.ValidateHints(nil) },
			minValid: 1, maxValid: math.MaxInt32,
		},
		{
			name:     "grid.ui.font_size",
			set:      func(c *config.Config, v int) { c.Grid.UI.FontSize = v },
			validate: func(c *config.Config) error { return c.ValidateGrid(nil, config.WrittenConfig{}) },
			minValid: 1,
			maxValid: math.MaxInt32,
			enable:   func(c *config.Config) { c.Grid.Enabled = true },
		},
		{
			name:     "monitor_select.ui.font_size",
			set:      func(c *config.Config, v int) { c.MonitorSelect.UI.FontSize = v },
			validate: (*config.Config).ValidateMonitorSelect,
			minValid: 1, maxValid: math.MaxInt32,
			enable: func(c *config.Config) { c.MonitorSelect.Enabled = true },
		},
		{
			name:     "monitor_select.ui.subtitle_font_size",
			set:      func(c *config.Config, v int) { c.MonitorSelect.UI.SubtitleFontSize = v },
			validate: (*config.Config).ValidateMonitorSelect,
			minValid: 1, maxValid: math.MaxInt32,
			enable: func(c *config.Config) { c.MonitorSelect.Enabled = true },
		},
		{
			name:     "sticky_modifiers.ui.font_size",
			set:      func(c *config.Config, v int) { c.StickyModifiers.UI.FontSize = v },
			validate: (*config.Config).ValidateStickyModifiers,
			minValid: 1, maxValid: math.MaxInt32,
			enable: func(c *config.Config) { c.StickyModifiers.Enabled = true },
		},
		{
			name:     "recursive_grid.ui.font_size",
			set:      func(c *config.Config, v int) { c.RecursiveGrid.UI.FontSize = v },
			validate: (*config.Config).ValidateRecursiveGrid,
			minValid: 1, maxValid: math.MaxInt32,
			enable: func(c *config.Config) { c.RecursiveGrid.Enabled = true },
		},
		{
			name:     "recursive_grid.ui.min_font_size",
			set:      func(c *config.Config, v int) { c.RecursiveGrid.UI.MinFontSize = v },
			validate: (*config.Config).ValidateRecursiveGrid,
			minValid: 1, maxValid: math.MaxInt32,
			enable: func(c *config.Config) { c.RecursiveGrid.Enabled = true },
		},
		{
			name:     "recursive_grid.ui.sub_key_preview_font_size",
			set:      func(c *config.Config, v int) { c.RecursiveGrid.UI.SubKeyPreviewFontSize = v },
			validate: (*config.Config).ValidateRecursiveGrid,
			minValid: 1,
			maxValid: math.MaxInt32,
			enable:   func(c *config.Config) { c.RecursiveGrid.Enabled = true },
		},
	}
}

// visionIntBounds lists the vision thresholds checked with `<= 0`.
func visionIntBounds() []intBound {
	return []intBound{
		{
			name:     "hints.vision.request_timeout_ms",
			set:      func(c *config.Config, v int) { c.Hints.Vision.RequestTimeoutMS = v },
			validate: func(c *config.Config) error { return c.ValidateHints(nil) },
			minValid: 1,
		},
		{
			name:     "hints.vision.rectangle_max_candidates",
			set:      func(c *config.Config, v int) { c.Hints.Vision.RectangleMaxCandidates = v },
			validate: func(c *config.Config) error { return c.ValidateHints(nil) },
			minValid: 1,
		},
	}
}

// smoothCursorIntBounds lists the smooth cursor integer fields with an
// inclusive lower limit. The relative duration is validated even with
// move_mouse_enabled off. A reload can turn the toggle on.
func smoothCursorIntBounds() []intBound {
	return []intBound{
		{
			name:     "smooth_cursor.relative_movement_duration",
			set:      func(c *config.Config, v int) { c.SmoothCursor.RelativeMovementDuration = v },
			validate: (*config.Config).ValidateSmoothCursor,
			minValid: motion.MinCursorAnimationDuration,
		},
	}
}

func TestConfig_SmoothCursorBounds(t *testing.T) {
	runIntBounds(t, smoothCursorIntBounds())
}

// validBase returns a config that every validator accepts, so a failure in a
// table case can only come from the single field that case changed.
func validBase(t *testing.T) *config.Config {
	t.Helper()

	cfg := config.DefaultConfig()

	assertConfigValid(t, cfg, "the default config")

	return cfg
}

// assertConfigValid fails if any validator rejects cfg.
func assertConfigValid(t *testing.T, cfg *config.Config, what string) {
	t.Helper()

	validators := map[string]func(*config.Config) error{
		"ValidateHints":           func(c *config.Config) error { return c.ValidateHints(nil) },
		"ValidateGrid":            func(c *config.Config) error { return c.ValidateGrid(nil, config.WrittenConfig{}) },
		"ValidateMonitorSelect":   (*config.Config).ValidateMonitorSelect,
		"ValidateStickyModifiers": (*config.Config).ValidateStickyModifiers,
		"ValidateRecursiveGrid":   (*config.Config).ValidateRecursiveGrid,
		"ValidateVirtualPointer":  (*config.Config).ValidateVirtualPointer,
		"ValidateMouseAction":     (*config.Config).ValidateMouseAction,
		"ValidateSmoothCursor":    (*config.Config).ValidateSmoothCursor,
		"ValidateSmoothScroll":    (*config.Config).ValidateSmoothScroll,
		// Nil sink, so only a refusal fails the case.
		"ValidateHeldRepeat": func(c *config.Config) error { return c.ValidateHeldRepeat(nil) },
	}

	for name, validate := range validators {
		err := validate(cfg)
		if err != nil {
			t.Fatalf("%s rejected %s: %v", name, what, err)
		}
	}
}

// assertRejected requires an error with the invalid-config code. A field that
// fails for an unrelated reason doesn't pass.
func assertRejected(t *testing.T, err error, field string, value any) {
	t.Helper()

	if err == nil {
		t.Errorf("%s = %v was accepted, want rejected", field, value)

		return
	}

	if code := derrors.GetCode(err); code != derrors.CodeInvalidConfig {
		t.Errorf("%s = %v rejected with code %q, want %q",
			field, value, code, derrors.CodeInvalidConfig)
	}
}

// runIntBounds asserts the accept/reject edge for each field in the table.
func runIntBounds(t *testing.T, bounds []intBound) {
	t.Helper()

	for _, bound := range bounds {
		t.Run(bound.name, func(t *testing.T) {
			newCfg := func() *config.Config {
				cfg := validBase(t)
				if bound.enable != nil {
					bound.enable(cfg)
				}

				return cfg
			}

			// One below the minimum must be rejected...
			cfg := newCfg()
			bound.set(cfg, bound.minValid-1)
			assertRejected(t, bound.validate(cfg), bound.name, bound.minValid-1)

			// ...as must values far out of range.
			for _, value := range []int{-1, math.MinInt32} {
				if value >= bound.minValid {
					continue
				}

				cfg = newCfg()
				bound.set(cfg, value)
				assertRejected(t, bound.validate(cfg), bound.name, value)
			}

			// The minimum itself must be accepted.
			cfg = newCfg()
			bound.set(cfg, bound.minValid)

			err := bound.validate(cfg)
			if err != nil {
				t.Errorf("%s = %d (the minimum) was rejected: %v",
					bound.name, bound.minValid, err)
			}

			if bound.maxValid > 0 {
				cfg = newCfg()
				bound.set(cfg, bound.maxValid)

				err := bound.validate(cfg)
				if err != nil {
					t.Errorf("%s = %d (the maximum) was rejected: %v",
						bound.name, bound.maxValid, err)
				}
			}
		})
	}
}

func TestConfig_FontSizeBounds(t *testing.T) {
	runIntBounds(t, fontSizeBounds())
}

func TestConfig_VisionIntBounds(t *testing.T) {
	runIntBounds(t, visionIntBounds())
}

func TestConfig_GridLabelLengthBounds(t *testing.T) {
	tests := []struct {
		name    string
		value   int
		wantErr bool
	}{
		{name: "default", value: config.DefaultConfig().Grid.MaxLabelLength},
		{name: "two-key coarse selection", value: 2},
		{name: "three-key coarse selection", value: 3},
		{name: "below supported coordinate length", value: 1, wantErr: true},
		{name: "above supported coordinate length", value: 5, wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := validBase(t)
			cfg.Grid.MaxLabelLength = testCase.value

			err := cfg.ValidateGrid(nil, config.WrittenConfig{})
			if testCase.wantErr {
				assertRejected(t, err, "grid.max_label_length", testCase.value)

				return
			}

			if err != nil {
				t.Errorf("grid.max_label_length = %d was rejected: %v", testCase.value, err)
			}
		})
	}
}

// unitFloatBound describes a float field limited to 0..1. inclusiveZero is
// true for validateUnitFloat (accepts 0) and false for
// validatePositiveUnitFloat (rejects 0).
type unitFloatBound struct {
	name          string
	set           func(*config.Config, float64)
	inclusiveZero bool
}

func unitFloatBounds() []unitFloatBound {
	return []unitFloatBound{
		{
			name:          "hints.vision.minimum_confidence",
			set:           func(c *config.Config, v float64) { c.Hints.Vision.MinimumConfidence = v },
			inclusiveZero: true,
		},
		{
			name:          "hints.vision.rectangle_min_size",
			set:           func(c *config.Config, v float64) { c.Hints.Vision.RectangleMinSize = v },
			inclusiveZero: true,
		},
		{
			name:          "hints.vision.merge_iou_threshold",
			set:           func(c *config.Config, v float64) { c.Hints.Vision.MergeIOUThreshold = v },
			inclusiveZero: false,
		},
		{
			name:          "hints.vision.button_min_confidence",
			set:           func(c *config.Config, v float64) { c.Hints.Vision.ButtonMinConfidence = v },
			inclusiveZero: false,
		},
		{
			name: "hints.vision.generic_clickable_min_confidence",
			set: func(c *config.Config, v float64) {
				c.Hints.Vision.GenericClickableMinConfidence = v
			},
			inclusiveZero: false,
		},
	}
}

func TestConfig_UnitFloatBounds(t *testing.T) {
	for _, bound := range unitFloatBounds() {
		t.Run(bound.name, func(t *testing.T) {
			// Above the range and below it are always rejected.
			for _, value := range []float64{-0.001, -1, 1.001, 2} {
				cfg := validBase(t)
				bound.set(cfg, value)
				assertRejected(t, cfg.ValidateHints(nil), bound.name, value)
			}

			// 1.0 is the inclusive upper bound for both variants.
			cfg := validBase(t)
			bound.set(cfg, 1)

			err := cfg.ValidateHints(nil)
			if err != nil {
				t.Errorf("%s = 1 (the inclusive maximum) was rejected: %v", bound.name, err)
			}

			// Zero is where the two variants differ.
			cfg = validBase(t)
			bound.set(cfg, 0)

			err = cfg.ValidateHints(nil)
			if bound.inclusiveZero {
				if err != nil {
					t.Errorf("%s = 0 was rejected, but this field allows zero: %v", bound.name, err)
				}
			} else {
				assertRejected(t, err, bound.name, 0.0)
			}

			// A mid-range value is always fine.
			cfg = validBase(t)
			bound.set(cfg, 0.5)

			err = cfg.ValidateHints(nil)
			if err != nil {
				t.Errorf("%s = 0.5 was rejected: %v", bound.name, err)
			}
		})
	}
}

// aspectPair describes a min/max aspect-ratio pair validated together.
type aspectPair struct {
	name    string
	setMin  func(*config.Config, float64)
	setMax  func(*config.Config, float64)
	readMin func(*config.Config) float64
	readMax func(*config.Config) float64
}

func aspectPairs() []aspectPair {
	return []aspectPair{
		{
			name:    "hints.vision rectangle aspect",
			setMin:  func(c *config.Config, v float64) { c.Hints.Vision.RectangleMinAspect = v },
			setMax:  func(c *config.Config, v float64) { c.Hints.Vision.RectangleMaxAspect = v },
			readMin: func(c *config.Config) float64 { return c.Hints.Vision.RectangleMinAspect },
			readMax: func(c *config.Config) float64 { return c.Hints.Vision.RectangleMaxAspect },
		},
		{
			name:    "hints.vision button aspect",
			setMin:  func(c *config.Config, v float64) { c.Hints.Vision.ButtonMinAspect = v },
			setMax:  func(c *config.Config, v float64) { c.Hints.Vision.ButtonMaxAspect = v },
			readMin: func(c *config.Config) float64 { return c.Hints.Vision.ButtonMinAspect },
			readMax: func(c *config.Config) float64 { return c.Hints.Vision.ButtonMaxAspect },
		},
	}
}

func TestConfig_AspectPairBounds(t *testing.T) {
	for _, pair := range aspectPairs() {
		t.Run(pair.name, func(t *testing.T) {
			// A non-positive minimum is rejected.
			for _, value := range []float64{0, -0.5} {
				cfg := validBase(t)
				pair.setMin(cfg, value)
				assertRejected(t, cfg.ValidateHints(nil), pair.name+" min", value)
			}

			// A non-positive maximum is rejected.
			for _, value := range []float64{0, -0.5} {
				cfg := validBase(t)
				pair.setMax(cfg, value)
				assertRejected(t, cfg.ValidateHints(nil), pair.name+" max", value)
			}

			// min > max is rejected even when both are positive.
			cfg := validBase(t)
			pair.setMin(cfg, 5)
			pair.setMax(cfg, 2)
			assertRejected(t, cfg.ValidateHints(nil), pair.name+" min>max", "5 > 2")

			// min == max is the inclusive edge and must be accepted.
			cfg = validBase(t)
			pair.setMin(cfg, 2)
			pair.setMax(cfg, 2)

			err := cfg.ValidateHints(nil)
			if err != nil {
				t.Errorf("%s with min == max == 2 was rejected: %v", pair.name, err)
			}

			// And the default pair must itself satisfy min <= max.
			cfg = validBase(t)
			if pair.readMin(cfg) > pair.readMax(cfg) {
				t.Errorf("%s default has min %v > max %v",
					pair.name, pair.readMin(cfg), pair.readMax(cfg))
			}
		})
	}
}

// visionSizeThresholds are the size fields validated by one `<= 0` chain.
// Each is tested alone so a dropped clause fails.
func visionSizeThresholds() []intBound {
	return []intBound{
		{
			name:     "hints.vision.button_icon_max_size",
			set:      func(c *config.Config, v int) { c.Hints.Vision.ButtonIconMaxSize = v },
			validate: func(c *config.Config) error { return c.ValidateHints(nil) },
			minValid: 1,
		},
		{
			name:     "hints.vision.link_max_height",
			set:      func(c *config.Config, v int) { c.Hints.Vision.LinkMaxHeight = v },
			validate: func(c *config.Config) error { return c.ValidateHints(nil) },
			minValid: 1,
		},
		{
			name:     "hints.vision.link_min_width",
			set:      func(c *config.Config, v int) { c.Hints.Vision.LinkMinWidth = v },
			validate: func(c *config.Config) error { return c.ValidateHints(nil) },
			minValid: 1,
		},
		{
			name:     "hints.vision.image_min_size",
			set:      func(c *config.Config, v int) { c.Hints.Vision.ImageMinSize = v },
			validate: func(c *config.Config) error { return c.ValidateHints(nil) },
			minValid: 1,
		},
		{
			name:     "hints.vision.checkbox_max_size",
			set:      func(c *config.Config, v int) { c.Hints.Vision.CheckboxMaxSize = v },
			validate: func(c *config.Config) error { return c.ValidateHints(nil) },
			minValid: 1,
		},
	}
}

func TestConfig_VisionSizeBounds(t *testing.T) {
	runIntBounds(t, visionSizeThresholds())
}

func TestConfig_VisionLinkAspectBound(t *testing.T) {
	for _, value := range []float64{0, -0.1, -1} {
		cfg := validBase(t)
		cfg.Hints.Vision.LinkMinAspect = value
		assertRejected(t, cfg.ValidateHints(nil), "hints.vision.link_min_aspect", value)
	}

	for _, value := range []float64{0.001, 1, 10} {
		cfg := validBase(t)
		cfg.Hints.Vision.LinkMinAspect = value

		err := cfg.ValidateHints(nil)
		if err != nil {
			t.Errorf("hints.vision.link_min_aspect = %v was rejected: %v", value, err)
		}
	}
}

func TestConfig_VisionNeedsDetector(t *testing.T) {
	cfg := validBase(t)
	cfg.Hints.Vision.DetectText = false
	cfg.Hints.Vision.DetectRectangles = false

	assertRejected(t, cfg.ValidateHints(nil), "hints.vision detectors", "both disabled")

	// Either one alone is enough.
	for _, useText := range []bool{true, false} {
		cfg = validBase(t)
		cfg.Hints.Vision.DetectText = useText
		cfg.Hints.Vision.DetectRectangles = !useText

		err := cfg.ValidateHints(nil)
		if err != nil {
			t.Errorf("vision with detect_text=%t, detect_rectangles=%t was rejected: %v",
				useText, !useText, err)
		}
	}
}

func TestConfig_AnimationScaleNegative(t *testing.T) {
	for _, value := range []float64{-0.001, -1} {
		cfg := validBase(t)
		cfg.MouseAction.Animation.StartScale = value
		assertRejected(t, cfg.ValidateMouseAction(), "mouse_action.animation.start_scale", value)

		cfg = validBase(t)
		cfg.MouseAction.Animation.EndScale = value
		assertRejected(t, cfg.ValidateMouseAction(), "mouse_action.animation.end_scale", value)
	}

	// Zero is the inclusive lower edge for both.
	cfg := validBase(t)
	cfg.MouseAction.Animation.StartScale = 0
	cfg.MouseAction.Animation.EndScale = 0

	err := cfg.ValidateMouseAction()
	if err != nil {
		t.Errorf("animation scales of 0 were rejected: %v", err)
	}
}

func TestConfig_ContourBounds(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*config.HintsContourConfig)
		wantErr bool
	}{
		{name: "default", mutate: func(*config.HintsContourConfig) {}},
		{name: "custom faint-edge profile", mutate: func(c *config.HintsContourConfig) {
			c.EdgeLowThreshold = 30
			c.EdgeHighThreshold = 90
			c.MaxTargetHeight = 300
		}},
		{name: "low equal to high", mutate: func(c *config.HintsContourConfig) {
			c.EdgeLowThreshold = 100
			c.EdgeHighThreshold = 100
		}},
		{
			name:    "zero timeout",
			mutate:  func(c *config.HintsContourConfig) { c.RequestTimeoutMS = 0 },
			wantErr: true,
		},
		{
			name:    "zero low threshold",
			mutate:  func(c *config.HintsContourConfig) { c.EdgeLowThreshold = 0 },
			wantErr: true,
		},
		{name: "low above high", mutate: func(c *config.HintsContourConfig) {
			c.EdgeLowThreshold = 230
		}, wantErr: true},
		{name: "high above the sobel range", mutate: func(c *config.HintsContourConfig) {
			c.EdgeHighThreshold = 1531
		}, wantErr: true},
		{name: "min width at max width", mutate: func(c *config.HintsContourConfig) {
			c.MinTargetWidth = c.MaxTargetWidth
		}, wantErr: true},
		{
			name:    "zero max height",
			mutate:  func(c *config.HintsContourConfig) { c.MaxTargetHeight = 0 },
			wantErr: true,
		},
		{
			name:    "negative same center slack",
			mutate:  func(c *config.HintsContourConfig) { c.SameCenterSlack = -1 },
			wantErr: true,
		},
		{
			name:    "zero square icon size",
			mutate:  func(c *config.HintsContourConfig) { c.SquareIconSize = 0 },
			wantErr: true,
		},
		{name: "flat line at container height", mutate: func(c *config.HintsContourConfig) {
			c.FlatLineHeight = c.ContainerHeight
		}, wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := validBase(t)
			testCase.mutate(&cfg.Hints.Contour)

			err := cfg.ValidateHints(nil)
			if testCase.wantErr {
				assertRejected(t, err, "hints.contour", testCase.name)

				return
			}

			if err != nil {
				t.Errorf("hints.contour %s was rejected: %v", testCase.name, err)
			}
		})
	}
}
