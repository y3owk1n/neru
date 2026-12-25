package modes

import (
	"cmp"
	"image"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	labelInitialCapacity = 2
)

type monitorSelectTarget struct {
	Name   string
	Bounds image.Rectangle
	Label  string
}

type monitorSelectSession struct {
	characters    []rune
	input         string
	targets       []monitorSelectTarget
	selectedIndex int
}

func newMonitorSelectSession(
	monitors []monitorSelectTarget,
	cfg configpkg.MonitorSelectConfig,
) *monitorSelectSession {
	if len(monitors) <= 1 {
		return nil
	}

	// Sort all monitors in a fixed spatial order so labels are deterministic
	// regardless of which monitor is current.
	sortSpatially(monitors)

	assignMonitorLabels(monitors, cfg.Characters)

	return &monitorSelectSession{
		characters:    []rune(cfg.Characters),
		targets:       monitors,
		selectedIndex: 0,
	}
}

func sortSpatially(monitors []monitorSelectTarget) {
	slices.SortStableFunc(monitors, func(left, right monitorSelectTarget) int {
		return compareSpatially(left.Bounds, left.Name, right.Bounds, right.Name)
	})
}

// distinctScreens returns screens in spatial order with mirrored outputs, which
// share bounds, counted once.
func distinctScreens(screens []ports.Screen) []ports.Screen {
	screens = slices.Clone(screens)
	slices.SortStableFunc(screens, func(left, right ports.Screen) int {
		return compareSpatially(left.Bounds, left.Name, right.Bounds, right.Name)
	})

	return slices.CompactFunc(screens, func(left, right ports.Screen) bool {
		return left.Bounds == right.Bounds
	})
}

// compareSpatially orders displays top to bottom, then left to right. Ties go
// to the smaller display, then the name. monitor_select labels and
// move_monitor cycles in this order.
func compareSpatially(
	leftBounds image.Rectangle, leftName string,
	rightBounds image.Rectangle, rightName string,
) int {
	return cmp.Or(
		cmp.Compare(leftBounds.Min.Y, rightBounds.Min.Y),
		cmp.Compare(leftBounds.Min.X, rightBounds.Min.X),
		cmp.Compare(leftBounds.Dy(), rightBounds.Dy()),
		cmp.Compare(leftBounds.Dx(), rightBounds.Dx()),
		strings.Compare(strings.ToLower(leftName), strings.ToLower(rightName)),
	)
}

func assignMonitorLabels(targets []monitorSelectTarget, characters string) {
	alphabet := []rune(characters)
	if len(alphabet) == 0 {
		return
	}

	for idx := range targets {
		targets[idx].Label = monitorSelectLabelForIndex(alphabet, idx)
	}
}

func monitorSelectLabelForIndex(alphabet []rune, index int) string {
	if len(alphabet) == 0 {
		return ""
	}

	base := len(alphabet)
	value := index + 1
	label := make([]rune, 0, labelInitialCapacity)

	for value > 0 {
		value--
		label = append(label, alphabet[value%base])
		value /= base
	}

	for left, right := 0, len(label)-1; left < right; left, right = left+1, right-1 {
		label[left], label[right] = label[right], label[left]
	}

	return string(label)
}

func (s *monitorSelectSession) Input() string {
	if s == nil {
		return ""
	}

	return s.input
}

func (s *monitorSelectSession) Targets() []monitorSelectTarget {
	if s == nil {
		return nil
	}

	targets := make([]monitorSelectTarget, len(s.targets))
	copy(targets, s.targets)

	return targets
}

func (s *monitorSelectSession) Selected() *monitorSelectTarget {
	if s == nil || len(s.targets) == 0 {
		return nil
	}

	if s.selectedIndex < 0 || s.selectedIndex >= len(s.targets) {
		return nil
	}

	return &s.targets[s.selectedIndex]
}

func (s *monitorSelectSession) Confirm() *monitorSelectTarget {
	return s.Selected()
}

func (s *monitorSelectSession) HandleCharacter(key string) *monitorSelectTarget {
	if s == nil {
		return nil
	}

	if utf8.RuneCountInString(key) != 1 {
		return nil
	}

	r, _ := utf8.DecodeRuneInString(key)
	if !s.supportsRune(r) {
		return nil
	}

	nextInput := s.input + string(r)

	matchIndices := s.matchingIndices(nextInput)
	if len(matchIndices) == 0 {
		return nil
	}

	s.input = nextInput

	s.selectedIndex = matchIndices[0]
	if len(matchIndices) == 1 && strings.EqualFold(s.targets[s.selectedIndex].Label, s.input) {
		return &s.targets[s.selectedIndex]
	}

	return nil
}

func (s *monitorSelectSession) Backspace() {
	if s == nil || s.input == "" {
		return
	}

	_, size := utf8.DecodeLastRuneInString(s.input)
	s.input = s.input[:len(s.input)-size]
	s.reselectAfterInputChange()
}

func (s *monitorSelectSession) Cycle(backward bool) {
	if s == nil || len(s.targets) == 0 {
		return
	}

	matchIndices := s.matchingIndices(s.input)
	if len(matchIndices) == 0 {
		matchIndices = make([]int, len(s.targets))
		for idx := range s.targets {
			matchIndices[idx] = idx
		}
	}

	currentPosition := 0
	for idx, absoluteIndex := range matchIndices {
		if absoluteIndex == s.selectedIndex {
			currentPosition = idx

			break
		}
	}

	if backward {
		currentPosition = (currentPosition - 1 + len(matchIndices)) % len(matchIndices)
	} else {
		currentPosition = (currentPosition + 1) % len(matchIndices)
	}

	s.selectedIndex = matchIndices[currentPosition]
}

func (s *monitorSelectSession) reselectAfterInputChange() {
	matchIndices := s.matchingIndices(s.input)
	if len(matchIndices) == 0 {
		if len(s.targets) > 0 {
			s.selectedIndex = 0
		}

		return
	}

	if slices.Contains(matchIndices, s.selectedIndex) {
		return
	}

	s.selectedIndex = matchIndices[0]
}

func (s *monitorSelectSession) matchingIndices(input string) []int {
	if len(s.targets) == 0 {
		return nil
	}

	if input == "" {
		indices := make([]int, len(s.targets))
		for idx := range s.targets {
			indices[idx] = idx
		}

		return indices
	}

	indices := make([]int, 0, len(s.targets))
	for idx, target := range s.targets {
		if strings.HasPrefix(strings.ToLower(target.Label), strings.ToLower(input)) {
			indices = append(indices, idx)
		}
	}

	return indices
}

func (s *monitorSelectSession) supportsRune(r rune) bool {
	for _, allowed := range s.characters {
		if unicode.ToLower(allowed) == unicode.ToLower(r) {
			return true
		}
	}

	return false
}
