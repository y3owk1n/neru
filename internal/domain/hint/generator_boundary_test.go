package hint_test

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/hint"
)

func TestNewAlphabetGenerator(t *testing.T) {
	tests := []struct {
		name       string
		characters string
		wantErr    bool
	}{
		{"one below the minimum is rejected", "a", true},
		{"empty is rejected", "", true},
		{"exactly the minimum is accepted", "ab", false},
		{"one above the minimum is accepted", "abc", false},
	}

	if hint.MinCharactersLength != 2 {
		t.Fatalf(
			"this test's fixtures assume MinCharactersLength == 2, got %d",
			hint.MinCharactersLength,
		)
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			generator, err := hint.NewAlphabetGenerator(
				testCase.characters,
				hint.LabelDirectionReverse,
			)

			if testCase.wantErr {
				if err == nil {
					t.Fatalf("NewAlphabetGenerator(%q) error = nil, want an error",
						testCase.characters)
				}

				return
			}

			if err != nil {
				t.Fatalf("NewAlphabetGenerator(%q) error = %v, want nil",
					testCase.characters, err)
			}

			// An accepted generator can label elements.
			if labels := generator.LabelsForTesting(4); len(labels) != 4 {
				t.Errorf("LabelsForTesting(4) returned %d labels, want 4", len(labels))
			}
		})
	}
}

func TestAlphabetGenerator_ReadingOrder(t *testing.T) {
	generator, err := hint.NewAlphabetGenerator("abcdefghij", hint.LabelDirectionReverse)
	if err != nil {
		t.Fatalf("NewAlphabetGenerator: %v", err)
	}

	// Out of order, and laid out so sorting by X or Y alone gives a different
	// sequence.
	type placed struct {
		id   string
		x, y int
	}

	input := []placed{
		{"row2-right", 300, 200},
		{"row1-right", 300, 100},
		{"row2-left", 100, 200},
		{"row1-left", 100, 100},
		{"row1-middle", 200, 100},
	}

	elements := make([]*element.Element, 0, len(input))

	for _, spec := range input {
		created, elemErr := element.NewElement(
			element.ID(spec.id),
			image.Rect(spec.x, spec.y, spec.x+50, spec.y+20),
			element.RoleButton,
		)
		if elemErr != nil {
			t.Fatalf("NewElement(%s): %v", spec.id, elemErr)
		}

		elements = append(elements, created)
	}

	hints, err := generator.Generate(context.Background(), elements)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	if len(hints) != len(elements) {
		t.Fatalf("Generate returned %d hints, want %d", len(hints), len(elements))
	}

	wantOrder := []string{"row1-left", "row1-middle", "row1-right", "row2-left", "row2-right"}

	gotOrder := make([]string, 0, len(hints))
	for _, generated := range hints {
		gotOrder = append(gotOrder, string(generated.Element().ID()))
	}

	if !slices.Equal(gotOrder, wantOrder) {
		t.Errorf("elements labeled in order %v, want reading order %v", gotOrder, wantOrder)
	}
}

func TestAlphabetGenerator_PrefixFree(t *testing.T) {
	for _, characters := range []string{"ab", "abc", "asdfghjkl"} {
		numChars := len(characters)

		// Sweep around numChars, numChars^2, numChars^3.
		counts := map[int]bool{1: true}
		for capacity := numChars; capacity <= numChars*numChars*numChars; capacity *= numChars {
			for _, delta := range []int{-1, 0, 1, 2} {
				if capacity+delta > 0 {
					counts[capacity+delta] = true
				}
			}
		}

		ordered := make([]int, 0, len(counts))
		for count := range counts {
			ordered = append(ordered, count)
		}

		slices.Sort(ordered)

		for _, direction := range []hint.LabelDirection{
			hint.LabelDirectionReverse,
			hint.LabelDirectionNormal,
		} {
			generator, err := hint.NewAlphabetGenerator(characters, direction)
			if err != nil {
				t.Fatalf("NewAlphabetGenerator(%q): %v", characters, err)
			}

			maxHints := generator.MaxHints()

			for _, count := range ordered {
				if count > maxHints {
					continue
				}

				t.Run(labelCaseName(characters, direction, count), func(t *testing.T) {
					labels := generator.LabelsForTesting(count)

					if len(labels) != count {
						t.Fatalf("got %d labels, want %d", len(labels), count)
					}

					assertLabelsUniqueAndPrefixFree(t, labels)
					assertLabelsNoLongerThanNecessary(t, labels, numChars, count)
				})
			}
		}
	}
}

// homeRow is the default hint characters, which split into asdfg and hjkl.
const homeRow = "asdfghjkl"

func TestAlphabetGenerator_HalvesWhileFit(t *testing.T) {
	for _, characters := range []string{"xyz", "abcde", homeRow, homeRow + "q"} {
		numChars := len(characters)
		upper := strings.ToUpper(characters)
		half := (numChars + 1) / 2

		// A hand with one key gets no alternation.
		capacity := 0
		if numChars-half > 1 {
			capacity = half * (numChars - half) * numChars
		}

		for _, direction := range []hint.LabelDirection{
			hint.LabelDirectionReverse,
			hint.LabelDirectionNormal,
		} {
			plain, err := hint.NewAlphabetGenerator(characters, direction)
			if err != nil {
				t.Fatalf("NewAlphabetGenerator(%q): %v", characters, err)
			}

			alternating, _ := hint.NewAlphabetGenerator(characters, direction)
			alternating.UpdateLabelAlternation(hint.LabelAlternationHalves)

			for count := 1; count <= plain.MaxHints(); count++ {
				labels := alternating.LabelsForTesting(count)
				name := labelCaseName(characters, direction, count)

				if len(labels) != count {
					t.Fatalf("%s: got %d labels, want %d", name, len(labels), count)
				}

				assertLabelsUniqueAndPrefixFree(t, labels)

				if count <= numChars || count > capacity {
					if want := plain.LabelsForTesting(count); !slices.Equal(labels, want) {
						t.Fatalf("%s: got %v, want the unalternated %v", name, labels, want)
					}

					continue
				}

				for _, label := range labels {
					for pos := 1; pos < len(label); pos++ {
						if (strings.IndexByte(upper, label[pos-1]) < half) ==
							(strings.IndexByte(upper, label[pos]) < half) {
							t.Fatalf("%s: label %q repeats a hand", name, label)
						}
					}
				}
			}
		}
	}
}

func TestAlphabetGenerator_HalvesOrder(t *testing.T) {
	tests := []struct {
		direction hint.LabelDirection
		count     int
		want      string
	}{
		{hint.LabelDirectionNormal, 12, "A S D F G H J K LA LS LD LF"},
		{hint.LabelDirectionNormal, 14, "A S D F G H J KA KS LA LS LD LF LG"},
		{hint.LabelDirectionReverse, 12, "AH SH DH FH GH HA JA KA LA AJ SJ DJ"},
	}

	for _, testCase := range tests {
		t.Run(labelCaseName(homeRow, testCase.direction, testCase.count), func(t *testing.T) {
			generator, err := hint.NewAlphabetGenerator(homeRow, testCase.direction)
			if err != nil {
				t.Fatalf("NewAlphabetGenerator: %v", err)
			}

			generator.UpdateLabelAlternation(hint.LabelAlternationHalves)

			if got := strings.Join(
				generator.LabelsForTesting(testCase.count),
				" ",
			); got != testCase.want {
				t.Errorf("labels = %s, want %s", got, testCase.want)
			}
		})
	}
}

// assertLabelsUniqueAndPrefixFree checks what the hint router depends on.
// Labels are distinct and none prefixes another.
func assertLabelsUniqueAndPrefixFree(t *testing.T, labels []string) {
	t.Helper()

	seen := make(map[string]int, len(labels))

	for idx, label := range labels {
		if label == "" {
			t.Errorf("label %d is empty", idx)

			continue
		}

		if prev, dup := seen[label]; dup {
			t.Errorf("labels %d and %d are both %q", prev, idx, label)
		}

		seen[label] = idx
	}

	sorted := slices.Clone(labels)
	slices.Sort(sorted)

	// Once sorted, a label can only prefix its successors, so one adjacent scan
	// is enough.
	for idx := 1; idx < len(sorted); idx++ {
		if strings.HasPrefix(sorted[idx], sorted[idx-1]) {
			t.Errorf("label %q is a prefix of %q; typing the former could never resolve",
				sorted[idx-1], sorted[idx])
		}
	}
}

// assertLabelsNoLongerThanNecessary fails when a label is longer than the
// shortest fixed length that addresses count elements with numChars
// characters.
func assertLabelsNoLongerThanNecessary(t *testing.T, labels []string, numChars, count int) {
	t.Helper()

	// Smallest L with numChars^L >= count.
	minimalLength := 1
	for capacity := numChars; capacity < count; capacity *= numChars {
		minimalLength++
	}

	longest := 0
	longestLabel := ""

	for _, label := range labels {
		if length := len([]rune(label)); length > longest {
			longest = length
			longestLabel = label
		}
	}

	if longest > minimalLength {
		t.Errorf(
			"longest label %q is %d characters; %d elements over a %d-character alphabet need at most %d",
			longestLabel,
			longest,
			count,
			numChars,
			minimalLength,
		)
	}
}

func labelCaseName(characters string, direction hint.LabelDirection, count int) string {
	name := "normal"
	if direction == hint.LabelDirectionReverse {
		name = "reverse"
	}

	return fmt.Sprintf("chars=%s/dir=%s/count=%d", characters, name, count)
}
