package screentext

import (
	"errors"
	"maps"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/y3owk1n/fude/vim"
)

var (
	// ErrReadOnly means the screen text can't be edited.
	ErrReadOnly = errors.New("the screen is read only")
	// ErrNotACommand is returned for an ex line with no handler.
	ErrNotACommand = errors.New("not a command")
	// ErrNoContainer means Ctrl+W found no container to move to.
	ErrNoContainer = errors.New("no container that way")
)

// Host is a vim.Host over screen text. The cursor is a byte offset and yanks
// go to onYank. Edits go to OnApply, which applies them in the app. They're
// also applied to the local text to keep the machine in step until the next
// read.
type Host struct {
	vim.Defaults

	text   *Text
	cursor int
	marks  map[rune]int
	onYank func(string)

	// Ex runs ex lines the machine doesn't handle, such as ":q". Nil refuses
	// all of them.
	Ex func(line string) error
	// OnApply takes the edits a command makes, and the command's keys. Nil
	// makes the text read only.
	OnApply func(edits []vim.Edit, label string) error
	// OnUndo takes u, and OnRedo takes <C-r>. Nil leaves nothing to undo.
	OnUndo, OnRedo func()
	// CanEdit, when set, can refuse any change, undo and redo included, such
	// as when keys can't reach the app.
	CanEdit func() error
}

// NewHost puts the cursor at pos. onYank receives yanked text, and may be
// nil.
func NewHost(text *Text, pos int, onYank func(string)) *Host {
	return &Host{text: text, cursor: pos, marks: map[rune]int{}, onYank: onYank}
}

// Screen returns the text the host holds.
func (h *Host) Screen() *Text { return h.text }

// Replace swaps in freshly read text with the cursor at pos. User marks,
// such as the last jump and the visual marks, are dropped since their offsets
// point into the old text. Machine marks stay.
func (h *Host) Replace(text *Text, pos int) {
	h.text, h.cursor = text, pos

	maps.DeleteFunc(h.marks, func(name rune, _ int) bool { return name < vim.OwnMarks })
}

// Unhandled moves between containers on a Ctrl+W key, and passes any other
// line the machine doesn't handle to Ex.
func (h *Host) Unhandled(line string) error {
	if count, key, ok := windowKey(line); ok {
		return h.moveContainer(key, count)
	}

	if h.Ex == nil {
		return ErrNotACommand
	}

	return h.Ex(line)
}

// windowKey reads a Ctrl+W line, such as "2<C-w>l", as its count and key.
func windowKey(line string) (int, string, bool) {
	prefix, key, ok := strings.Cut(line, "<C-w>")
	if !ok {
		return 0, "", false
	}

	count, err := strconv.Atoi(prefix)
	if err != nil {
		count = 1
	}

	return count, key, true
}

// Text returns the text the host holds.
func (h *Host) Text() vim.Text { return h.text }

// Cursor returns the cursor's byte offset.
func (h *Host) Cursor() int { return h.cursor }

// SetCursor moves the cursor.
func (h *Host) SetCursor(pos int) { h.cursor = pos }

// Apply hands edits to OnApply and applies them to the local text so the
// machine sees the result until the next read.
func (h *Host) Apply(edits []vim.Edit, label string) error {
	err := h.Editable()
	if err != nil {
		return err
	}

	err = h.OnApply(edits, label)
	if err != nil {
		return err
	}

	h.text = h.text.Edit(edits)

	return nil
}

// Editable refuses insert and replace mode when no OnApply makes edits, or
// when CanEdit refuses.
func (h *Host) Editable() error {
	if h.OnApply == nil {
		return ErrReadOnly
	}

	if h.CanEdit != nil {
		return h.CanEdit()
	}

	return nil
}

// Undo hands u to OnUndo and leaves the cursor where it is.
func (h *Host) Undo() (int, int, error) {
	if h.OnUndo == nil {
		return 0, 0, vim.ErrNoStep
	}

	if h.CanEdit != nil {
		err := h.CanEdit()
		if err != nil {
			return 0, 0, err
		}
	}

	h.OnUndo()

	return h.cursor, h.cursor, nil
}

// Redo hands <C-r> to OnRedo and leaves the cursor where it is.
func (h *Host) Redo() (int, int, error) {
	if h.OnRedo == nil {
		return 0, 0, vim.ErrNoStep
	}

	if h.CanEdit != nil {
		err := h.CanEdit()
		if err != nil {
			return 0, 0, err
		}
	}

	h.OnRedo()

	return h.cursor, h.cursor, nil
}

// SetMark keeps a mark, except a lettered one, which the next scroll or edit
// would leave on other text. So m sets nothing and ' finds no mark.
func (h *Host) SetMark(name rune, pos int) {
	if name < vim.OwnMarks && unicode.IsLetter(name) {
		return
	}

	h.marks[name] = pos
}

// Mark returns a mark. A mark past the end of the text, left by a read of a
// longer screen, is unset.
func (h *Host) Mark(name rune) (int, bool) {
	pos, ok := h.marks[name]
	if !ok || pos > h.text.Len() {
		return 0, false
	}

	return pos, true
}

// DeleteMark unsets a mark.
func (h *Host) DeleteMark(name rune) { delete(h.marks, name) }

// Viewport shows every line, unwrapped.
func (h *Host) Viewport() (int, int, int) { return 0, h.text.Lines(), math.MaxInt }

// SetTop does nothing, since every line shows.
func (h *Host) SetTop(int) {}

// Goal is the pixel column at the middle of the character at pos, so j and
// k go straight down in any font. Past the end it's the last character's
// right edge.
func (h *Host) Goal(pos int) (int, bool) {
	box := h.text.boxAt(pos)
	if pos >= len(h.text.boxes) {
		return box.Max.X, true
	}

	return (box.Min.X + box.Max.X) / halfDivisor, true
}

// AtGoal returns the character of the line at start nearest the pixel column
// goal, or start on an empty line.
func (h *Host) AtGoal(start, goal int) int {
	best, bestDistance := start, -1

	for char := graphemes.FromString(h.text.s[start:vim.LineEnd(h.text, start)]); char.Next(); {
		pos := start + char.Start()
		box := h.text.boxes[pos]

		distance := max(box.Min.X-goal, 0, goal-box.Max.X)
		if bestDistance < 0 || distance < bestDistance {
			best, bestDistance = pos, distance
		}
	}

	return best
}

// Clipboard is empty, since the screen pastes nowhere.
func (h *Host) Clipboard() (string, error) { return "", nil }

// SetClipboard hands yanked text to onYank.
func (h *Host) SetClipboard(text string) error {
	if h.onYank != nil {
		h.onYank(text)
	}

	return nil
}

// moveContainer moves the cursor count containers like Ctrl+W between
// windows. h, j, k and l pick the nearest container that way, w and W the
// next and previous in reading order. The cursor moves to the character
// nearest its old screen position.
func (h *Host) moveContainer(key string, count int) error {
	from, ok := h.text.ContainerAt(h.cursor)
	if !ok || len(h.text.containers) < 2 {
		return ErrNoContainer
	}

	point, _ := h.text.Point(h.cursor)
	cursor, moved := h.cursor, false

	for range max(count, 1) {
		next, found := h.text.neighbor(from, key)
		if !found {
			break
		}

		cursor, moved = h.text.NearestIn(next, point), true

		if from, found = h.text.ContainerAt(cursor); !found {
			break
		}
	}

	if !moved {
		return ErrNoContainer
	}

	h.cursor = cursor

	return nil
}

// NewMachine returns a vim machine over host. Search is smartcase and matches
// Fold output, so romanized letters find any script. Yanks go to the
// clipboard and the default keymap is applied. The caller registers every
// mapped command except the icon moves.
func NewMachine(host *Host) *vim.Machine {
	machine := vim.New(host)
	machine.IgnoreCase(true, true)
	machine.Fold(Fold)
	machine.UseClipboard(true)
	machine.Object("ic", containerObject(false))
	machine.Object("ac", containerObject(true))

	// ]i and [i go to the next and the previous icon, as [[ and ]] go to
	// sections.
	for name, back := range map[string]bool{PlugNextIcon: false, PlugPrevIcon: true} {
		machine.Command(name, func(_ vim.Text, pos, count int) ([]vim.Edit, string) {
			if target, ok := host.text.IconAfter(pos, count, back); ok {
				host.SetCursor(target)
			}

			return nil, ""
		})
	}

	DefaultKeymap().Apply(machine)

	return machine
}

// containerObject is the container under the cursor as a text object. With
// around it includes the blank line after. A count, or repeating it in visual
// mode, widens to the parent, so 2ic is the container's parent.
func containerObject(around bool) func(vim.Text, int, int) (int, int, bool) {
	return func(text vim.Text, start, end int) (int, int, bool) {
		screen, found := text.(*Text)
		if !found {
			return 0, 0, false
		}

		return screen.enclosing(start, end, around)
	}
}
