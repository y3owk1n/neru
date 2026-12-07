package vision

import (
	"image"
	"testing"
)

// regionsFromWords maps OCR words into screen regions: coordinate space,
// confidence scale, and which findings get a hint.

// Placeholder words. Nothing depends on the text.
const (
	labelSave   = "Save"
	labelSubmit = "Submit"
)

func TestRegionsFromWords_Translates(t *testing.T) {
	// A word 10 pixels into a capture of a window at (400, 300) maps to
	// (410, 320) on screen.
	words := []recognizedWord{
		{Text: labelSave, Bounds: image.Rect(10, 20, 60, 40), Confidence: 0.9},
	}

	regions := regionsFromWords(
		words,
		image.Rect(400, 300, 900, 700),
		image.Rect(0, 0, 500, 400),
		0,
	)

	if len(regions) != 1 {
		t.Fatalf("got %d regions, want 1", len(regions))
	}

	want := image.Rect(410, 320, 460, 340)
	if regions[0].Bounds != want {
		t.Errorf("bounds %v, want %v", regions[0].Bounds, want)
	}

	if !regions[0].IsText {
		t.Error("an OCR word produced a region that does not claim to be text")
	}

	if regions[0].Label != labelSave {
		t.Errorf("label %q, want %q", regions[0].Label, labelSave)
	}

	if regions[0].Score != 0.9 {
		t.Errorf("score %v, want 0.9", regions[0].Score)
	}
}

// TestRegionsFromWords_OutputScale uses a 2x output, where the
// compositor returns physical pixels.
func TestRegionsFromWords_OutputScale(t *testing.T) {
	words := []recognizedWord{
		{Text: "OK", Bounds: image.Rect(100, 200, 300, 260), Confidence: 0.8},
	}

	// A 500x400 region captured at 2x comes back as 1000x800.
	regions := regionsFromWords(words, image.Rect(0, 0, 500, 400), image.Rect(0, 0, 1000, 800), 0)

	if len(regions) != 1 {
		t.Fatalf("got %d regions, want 1", len(regions))
	}

	want := image.Rect(50, 100, 150, 130)
	if regions[0].Bounds != want {
		t.Errorf("bounds %v, want %v", regions[0].Bounds, want)
	}
}

func TestRegionsFromWords_DropsUnusable(t *testing.T) {
	tests := []struct {
		name string
		word recognizedWord
	}{
		{"empty text", recognizedWord{Text: "", Bounds: image.Rect(0, 0, 10, 10), Confidence: 0.9}},
		{
			"whitespace only",
			recognizedWord{Text: "  \n\t ", Bounds: image.Rect(0, 0, 10, 10), Confidence: 0.9},
		},
		{
			"below the confidence floor",
			recognizedWord{Text: labelSave, Bounds: image.Rect(0, 0, 10, 10), Confidence: 0.2},
		},
		{
			"zero-area box",
			recognizedWord{Text: labelSave, Bounds: image.Rect(5, 5, 5, 5), Confidence: 0.9},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			regions := regionsFromWords(
				[]recognizedWord{test.word},
				image.Rect(0, 0, 100, 100),
				image.Rect(0, 0, 100, 100),
				0.5,
			)
			if len(regions) != 0 {
				t.Errorf("got %d regions, want none: %+v", len(regions), regions)
			}
		})
	}
}

func TestRegionsFromWords_ConfidenceFloor(t *testing.T) {
	words := []recognizedWord{
		{Text: labelSave, Bounds: image.Rect(0, 0, 40, 10), Confidence: 0.5},
	}

	regions := regionsFromWords(words, image.Rect(0, 0, 100, 100), image.Rect(0, 0, 100, 100), 0.5)
	if len(regions) != 1 {
		t.Fatalf("got %d regions, want 1", len(regions))
	}
}

func TestRegionsFromWords_Unmappable(t *testing.T) {
	words := []recognizedWord{
		{Text: labelSave, Bounds: image.Rect(0, 0, 40, 10), Confidence: 0.9},
	}

	for _, test := range []struct {
		name        string
		region      image.Rectangle
		imageBounds image.Rectangle
	}{
		{"empty region", image.Rectangle{}, image.Rect(0, 0, 100, 100)},
		{"empty image", image.Rect(0, 0, 100, 100), image.Rectangle{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if regions := regionsFromWords(
				words,
				test.region,
				test.imageBounds,
				0,
			); regions != nil {
				t.Errorf("got %v, want nil", regions)
			}
		})
	}
}

func TestRegionsFromWords_Clips(t *testing.T) {
	words := []recognizedWord{
		{Text: "Edge", Bounds: image.Rect(90, 90, 130, 130), Confidence: 0.9},
	}

	regions := regionsFromWords(words, image.Rect(0, 0, 100, 100), image.Rect(0, 0, 100, 100), 0)
	if len(regions) != 1 {
		t.Fatalf("got %d regions, want 1", len(regions))
	}

	want := image.Rect(90, 90, 100, 100)
	if regions[0].Bounds != want {
		t.Errorf("bounds %v, want %v", regions[0].Bounds, want)
	}
}

// elementsFromRegions turns a classified region into an element with a native
// role, the recognized text as title, and an ID stable for the same box.

func TestElementsFromRegions_Classification(t *testing.T) {
	classifier := &regionClassifier{roles: atspiClassifierRoles}

	regions := []DetectedRegion{
		{Bounds: image.Rect(100, 100, 220, 130), Score: 0.8, IsText: true, Label: labelSubmit},
	}

	elements, skipped := elementsFromRegions(regions, classifier)
	if skipped != 0 {
		t.Errorf("skipped %d regions, want 0", skipped)
	}

	if len(elements) != 1 {
		t.Fatalf("got %d elements, want 1", len(elements))
	}

	if got := string(elements[0].Role()); got != atspiClassifierRoles.Button {
		t.Errorf("role %q, want %q", got, atspiClassifierRoles.Button)
	}

	if elements[0].Title() != labelSubmit {
		t.Errorf("title %q, want %q", elements[0].Title(), labelSubmit)
	}

	if !elements[0].IsClickable() {
		t.Error("a classified button produced a non-clickable element")
	}
}

func TestElementsFromRegions_Degenerate(t *testing.T) {
	classifier := &regionClassifier{roles: axClassifierRoles}

	regions := []DetectedRegion{
		{Bounds: image.Rect(5, 5, 5, 5), Score: 0.9, IsText: true, Label: "gone"},
		{Bounds: image.Rect(0, 0, 120, 30), Score: 0.9, IsText: true, Label: "kept"},
	}

	elements, skipped := elementsFromRegions(regions, classifier)
	if len(elements) != 1 {
		t.Fatalf("got %d elements, want 1", len(elements))
	}

	if skipped != 1 {
		t.Errorf("skipped %d, want 1", skipped)
	}
}

func TestElementsFromRegions_StableID(t *testing.T) {
	classifier := &regionClassifier{roles: axClassifierRoles}
	region := DetectedRegion{
		Bounds: image.Rect(10, 20, 130, 50),
		Score:  0.9,
		IsText: true,
		Label:  "OK",
	}

	first, _ := elementsFromRegions([]DetectedRegion{region}, classifier)
	second, _ := elementsFromRegions([]DetectedRegion{region}, classifier)

	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("got %d and %d elements, want 1 each", len(first), len(second))
	}

	if first[0].ID() != second[0].ID() {
		t.Errorf("IDs %q and %q differ for the same box", first[0].ID(), second[0].ID())
	}
}
