package modes

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/y3owk1n/fude/vim"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/services"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/screentext"
)

const (
	// vimClipboardTimeout bounds a yank's clipboard write, which runs off h.mu.
	vimClipboardTimeout = 2 * time.Second
	// vimScrollSettle is the shortest time between two scrolls, so a held key
	// doesn't outrun the app. It limits keys. The read waits for the screen to
	// stop moving.
	vimScrollSettle = 150 * time.Millisecond
	// vimClickSettle gives the app time to handle a click, or each step of a
	// drag. Chromium drops a drag whose steps arrive with no gap.
	vimClickSettle = 60 * time.Millisecond
	// vimFlashDuration is how long a yank's flash stays on screen.
	vimFlashDuration = 250 * time.Millisecond
	// vimPastLineEnd is how far right of a line's last character to click to
	// put the caret at the line's end.
	vimPastLineEnd = 2
	// vimQuarter divides a size into quarters.
	vimQuarter = 4
	// vimLineSpacing over vimHalf is a line's pitch as a share of its glyphs'
	// height.
	vimLineSpacing = 3
)

// vimLandLimit bounds vimAwaitLine's wait for a change, polling every
// vimLandPoll. vimLandRows is the extra lines below the changed one it reads,
// for wrapping.
const (
	vimLandLimit = time.Second
	vimLandPoll  = 20 * time.Millisecond
	vimLandRows  = 2
)

// vimGlideLimit bounds a click's wait for the cursor glide, since
// smooth_cursor.max_duration has no ceiling and the wait holds h.mu.
const vimGlideLimit = time.Second

// The chords vim mode sends the app for u and Ctrl+R, and to erase.
const (
	vimKeyUndo  = "Primary+z"
	vimKeyRedo  = "Primary+Shift+z"
	vimKeyErase = "Delete"
	// vimKeyExtend grows the app's selection by one character, and
	// vimKeyExtendBack grows it backwards.
	vimKeyExtend     = "Shift+Right"
	vimKeyExtendBack = "Shift+Left"
	// vimKeyLeft moves the app's caret back one character.
	vimKeyLeft = "Left"
)

// vimCaretIn is where to click to put the app's caret before the character at
// pos. It's halfway between that character's middle and the previous one's,
// each capped at the narrower width, so slightly off boxes and wide word gaps
// still land on the boundary. At a line start it's a quarter into the first
// character, at the end just past the last.
func vimCaretIn(text *screentext.Text, pos int) image.Point {
	box, ok := text.Box(pos)
	atEnd := !ok || text.Slice(pos, pos+1) == "\n"
	startsLine := pos == 0 || text.Slice(pos-1, pos) == "\n"

	switch {
	case atEnd:
		prev, _ := text.Box(max(min(pos, text.Len())-1, 0))

		return image.Pt(prev.Max.X+vimPastLineEnd, (prev.Min.Y+prev.Max.Y)/vimHalf)
	case startsLine:
		return image.Pt(box.Min.X+box.Dx()/vimQuarter, (box.Min.Y+box.Max.Y)/vimHalf)
	default:
		prev, _ := text.Box(pos - 1)
		half := min(prev.Dx(), box.Dx()) / vimHalf
		prevMiddle := max((prev.Min.X+prev.Max.X)/vimHalf, box.Min.X-half)
		middle := min((box.Min.X+box.Max.X)/vimHalf, box.Min.X+half)

		return image.Pt((prevMiddle+middle)/vimHalf, (box.Min.Y+box.Max.Y)/vimHalf)
	}
}

// vimSelectIn selects [start, end) in the app with a click before start and
// one Shift+Right per app character. Some apps treat Shift+click as a plain
// click.
//
// A range starting in a line's padding clicks the first character. A range
// starting at a line break (dd on the last line) clicks its end and selects
// backwards, since the line above may be outside the field.
func (h *handlerState) vimSelectIn(text *screentext.Text, start, end int) bool {
	start, end = vimBreakBefore(text, start, end)

	extend, from := vimKeyExtend, text.AppStart(start)
	if text.Slice(start, min(start+1, text.Len())) == "\n" {
		extend, from = vimKeyExtendBack, end
	}

	if !h.vimClick(vimCaretIn(text, from)) {
		return false
	}

	h.vimFeed(slices.Repeat([]string{extend}, text.AppChars(start, end))...)

	return true
}

// vimBreakBefore shifts whole lines [start, end) that end their container to
// take the line break before them. The break after is a gap vim adds between
// containers that a field doesn't have, so dd on a field's last line would
// leave a stray break.
func vimBreakBefore(text *screentext.Text, start, end int) (int, int) {
	if start == 0 || text.Slice(start-1, start) != "\n" || text.Slice(end-1, end) != "\n" {
		return start, end
	}

	container, inContainer := text.ContainerAt(start)
	next, inNext := text.ContainerAt(end)

	if !inContainer || (end < text.Len() && inNext && next == container) {
		return start, end
	}

	return start - 1, end - 1
}

// vimAwaitLine waits until the screen shows the edited line, reading a band
// from that line down in case it wraps. Some apps (browsers) handle a click
// before earlier keys, so the next click must wait. False if the change
// doesn't show within vimLandLimit.
func (h *handlerState) vimAwaitLine(before *screentext.Text, edits []vim.Edit) bool {
	lineEnd := func(line int) int {
		if line+1 < before.Lines() {
			return before.LineStart(line+1) - 1
		}

		return before.Len()
	}

	// The last edit can take the line break (J), so the change runs to the end
	// of the line it ends on.
	line := before.LineOf(edits[0].Start)
	start, shown := before.LineStart(line), lineEnd(line)
	end := lineEnd(before.LineOf(edits[len(edits)-1].End))

	var changed strings.Builder

	from := start
	for _, edit := range edits {
		changed.WriteString(before.Slice(from, edit.Start))
		changed.WriteString(edit.Text)
		from = edit.End
	}

	changed.WriteString(before.Slice(max(from, start), end))

	level, visible := vimLandLevel(before.Slice(start, shown), changed.String())
	if !visible {
		return false
	}

	want := vimLandKey(changed.String(), level)

	first, found := lineRect(before, before.AppStart(start), max(end, start+1))
	if !found {
		return false
	}

	region := h.vim.region
	left := first.Min.X

	if index, ok := before.ContainerAt(start); ok {
		left = min(left, before.Containers()[index].Bounds.Min.X)
	}

	pitch := first.Dy() * vimLineSpacing / vimHalf
	rows := vimLandRows + utf8.RuneCountInString(want)*before.CellWidth()/max(region.Max.X-left, 1)
	band := image.Rect(left, first.Min.Y-first.Dy()/vimQuarter, region.Max.X, first.Min.Y+rows*pitch).
		Intersect(region)

	deadline := time.Now().Add(vimLandLimit)

	for {
		read, _, err := h.readVimText(band)
		if err == nil && strings.Contains(vimLandKey(read.String(), level), want) {
			return true
		}

		if time.Now().After(deadline) {
			return false
		}

		time.Sleep(vimLandPoll)
	}
}

// vimLandLevel returns the loosest vimLandKey level that tells line from
// changed, or false if none does (e.g. a spaces only change).
func vimLandLevel(line, changed string) (int, bool) {
	for level := range vimLandLevels {
		if vimLandKey(line, level) != vimLandKey(changed, level) {
			return level, true
		}
	}

	return 0, false
}

// vimLandKey is text as vimAwaitLine compares it, without spaces (the fast
// read guesses them) or non-ASCII. Level 0 keeps lowercased letters and
// digits, 0 as o, minus the thin letters a caret reads as. Level 1 keeps case
// and thin letters. Level 2 adds punctuation. Stricter levels may wait for the
// caret to blink off.
func vimLandKey(text string, level int) string {
	return strings.Map(func(char rune) rune {
		if level == 0 {
			switch char = unicode.ToLower(char); {
			case char == '0':
				return 'o'
			case strings.ContainsRune(vimCaretLike, char):
				return -1
			}
		}

		switch {
		case char > unicode.MaxASCII || unicode.IsSpace(char) || !unicode.IsGraphic(char):
			return -1
		case level < vimLandPunctuation && !unicode.IsLetter(char) && !unicode.IsDigit(char):
			return -1
		}

		return char
	}, text)
}

// vimLandLevels is vimLandKey's level count. vimLandPunctuation is the first
// level that keeps punctuation.
const (
	vimLandLevels      = 3
	vimLandPunctuation = 2
)

// vimCaretLike are the characters a fast read can see the app's caret as.
const vimCaretLike = "il1"

// vimWithoutIndent strips blanks after each line break, and a blank only first
// line. An indent read off the screen is padding the app doesn't have as text,
// and the app indents new lines itself.
func vimWithoutIndent(text string) string {
	if !strings.Contains(text, "\n") {
		return text
	}

	lines := strings.Split(text, "\n")
	if strings.TrimLeft(lines[0], " \t") == "" {
		lines[0] = ""
	}

	for index := 1; index < len(lines); index++ {
		lines[index] = strings.TrimLeft(lines[index], " \t")
	}

	return strings.Join(lines, "\n")
}

// vimTypeOver types keys over the selected text of edit, or erases it when
// edit has none.
func (h *handlerState) vimTypeOver(edit vim.Edit, keys []string) {
	if edit.Text == "" && edit.End > edit.Start {
		h.vimFeed(vimKeyErase)

		return
	}

	h.vimFeed(keys...)
}

// vimSameRun reports whether start and end are on one line of one container,
// so arrow keys can move between them. Side by side fields can share a read
// line, but arrows don't cross between them.
func vimSameRun(text *screentext.Text, start, end int) bool {
	first, inFirst := text.ContainerAt(start)
	last, inLast := text.ContainerAt(end)

	return inFirst == inLast && first == last && !strings.Contains(text.Slice(start, end), "\n")
}

// vimClick left clicks p and waits for the app to place its caret. False if
// the click failed, and then no key may follow.
func (h *handlerState) vimClick(p image.Point) bool {
	err := h.actionService.PerformActionAtPoint(h.ctx, string(action.NameLeftClick), p, 0)
	if err != nil {
		h.logger.Warn("Vim click failed", zap.Error(err))

		return false
	}

	time.Sleep(vimClickSettle)

	return true
}

// vimNoticeClickFailed is the status notice when an edit's caret click fails.
const vimNoticeClickFailed = "stopped, the click that places the caret failed"

// vimStopEdit abandons an edit whose caret click failed. The machine already
// made it, so it leaves insert mode and re-reads the screen.
func (h *handlerState) vimStopEdit(anchor image.Point) {
	session := h.vim
	session.edits, session.lastInsert = nil, nil

	if session.machine.Mode() == vim.Insert {
		h.feedVim(vimEscape)
	}

	session.notice = vimNoticeClickFailed

	h.rereadVim(anchor)
}

// vimDragRange drags from start to end so the app selects [start, end).
func (h *handlerState) vimDragRange(start, end int) {
	text := h.vim.host.Screen()
	press, release := vimCaretIn(text, start), vimCaretIn(text, max(end, start+1))

	steps := []struct {
		name  action.Name
		point image.Point
	}{
		{action.NameLeftMouseDown, press},
		{action.NameMoveMouse, release},
		{action.NameLeftMouseUp, release},
	}

	for index, step := range steps {
		if index > 0 {
			time.Sleep(vimClickSettle)
		}

		err := h.actionService.PerformActionAtPoint(h.ctx, string(step.name), step.point, 0)
		if err != nil {
			h.logger.Warn("Vim drag failed", zap.String("step", string(step.name)), zap.Error(err))

			return
		}
	}
}

// vimFeed sends keys to the app. A key that fails stops the rest.
func (h *handlerState) vimFeed(keys ...string) bool {
	if h.keyFeed == nil {
		return false
	}

	for _, key := range keys {
		// Don't log the key or the error. It's a keystream.
		err := h.keyFeed.Feed(h.ctx, key)
		if err != nil {
			h.logger.Debug("Failed to send a key to the app")

			return false
		}
	}

	return true
}

// vimApplyEdits makes a command's edits in the app with clicks and keys.
// Deletions select and erase, replacements select and type, insertions click
// and type. They run last to first so earlier positions don't move. Then the
// screen is re-read, or typing starts if the machine is in insert mode.
func (h *handlerState) vimApplyEdits(edits []vim.Edit) {
	session := h.vim
	before := session.before
	anchor := vimCaretIn(before, edits[0].Start)

	// A change leaves its text selected for the first typed key to replace.
	// Erasing first lets smart delete eat a neighboring space.
	if len(edits) == 1 && edits[0].Text == "" && edits[0].End > edits[0].Start &&
		session.machine.Mode() == vim.Insert {
		if !h.vimSelectIn(before, edits[0].Start, edits[0].End) {
			h.vimStopEdit(anchor)

			return
		}

		session.edits = nil
		session.eraseOnEscape = true

		h.vimStartTyping(anchor, false)

		return
	}

	held, heldErr := h.actionService.CursorPosition(h.ctx)

	// after is the previous change made (later in the text). typed is how far
	// past its start the caret sits.
	var after *vim.Edit

	typed := 0

	// lineEdits are the changes since the last click, all on one line, which
	// must show on screen before a click on another line.
	var lineEdits []vim.Edit

	clicked := true

	for index, edit := range slices.Backward(edits) {
		// OnApply refused any edit with text no key types.
		keys, _ := vimEditKeys(edit.Text)

		// Deleting only padding (dw from column 0) takes nothing the app has.
		// Erasing with nothing selected would join the line to the one above.
		if edit.Text == "" && before.AppChars(edit.Start, edit.End) == 0 {
			continue
		}

		chained := after != nil && vimSameRun(before, edit.Start, after.Start)

		if !chained && lineEdits != nil {
			if !h.vimAwaitLine(before, lineEdits) {
				session.notice = fmt.Sprintf(
					"stopped with %d left, the app did not show the last change", index+1)

				break
			}

			lineEdits = nil
		}

		switch {
		case chained:
			// Same run as the last change, so arrow keys get there without a
			// click.
			h.vimFeed(
				slices.Repeat(
					[]string{vimKeyLeft},
					typed+before.AppChars(edit.End, after.Start),
				)...)
			h.vimFeed(
				slices.Repeat([]string{vimKeyExtendBack}, before.AppChars(edit.Start, edit.End))...)
			h.vimTypeOver(edit, keys)
		case edit.End > edit.Start:
			if clicked = h.vimSelectIn(before, edit.Start, edit.End); clicked {
				h.vimTypeOver(edit, keys)
			}
		default:
			if clicked = h.vimClick(vimCaretIn(before, edit.Start)); clicked {
				h.vimFeed(keys...)
			}
		}

		if !clicked {
			break
		}

		lineEdits = append([]vim.Edit{edit}, lineEdits...)

		after, typed = &edit, len(keys)
	}

	session.edits = nil

	// With the pointer held, put it back where the user had it.
	if !session.follow && heldErr == nil {
		_ = h.actionService.MoveCursorToPoint(h.ctx, held)
	}

	if !clicked {
		h.vimStopEdit(anchor)

		return
	}

	if session.machine.Mode() == vim.Insert {
		h.vimStartTyping(h.vimTypingStart(before, edits[0], anchor), false)

		return
	}

	session.lastInsert = nil

	h.rereadVim(anchor)
}

// vimTypingStart is where typing begins after the edit that entered insert
// mode. That's anchor unless the edit typed a line break (o, O). Then the
// caret moves back over the text after the cursor, and typing starts at the
// new line's start, one line height below anchor per break before the cursor.
func (h *handlerState) vimTypingStart(
	before *screentext.Text,
	edit vim.Edit,
	anchor image.Point,
) image.Point {
	if !strings.Contains(edit.Text, "\n") {
		return anchor
	}

	cursor := min(max(h.vim.host.Cursor()-edit.Start, 0), len(edit.Text))

	// The x stops the text after the cursor being stripped as indent.
	back := utf8.RuneCountInString(vimWithoutIndent("x"+edit.Text[cursor:])) - 1
	h.vimFeed(slices.Repeat([]string{vimKeyLeft}, back)...)

	box, found := before.Box(before.AppStart(before.LineStart(before.LineOf(edit.Start))))
	if !found {
		return anchor
	}

	breaks := strings.Count(edit.Text[:cursor], "\n")

	return image.Pt(box.Min.X-1, anchor.Y+breaks*box.Dy()*vimLineSpacing/vimHalf)
}

// vimEditKeys returns the keys that type text into the app, or false if a
// character has no key. Indent and icons (with their trailing space) are
// dropped, since the app has neither as text.
func vimEditKeys(text string) ([]string, bool) {
	text = strings.ReplaceAll(text, screentext.IconGlyph+" ", "")
	text = strings.ReplaceAll(text, screentext.IconGlyph, "")

	return screentext.FeedKeys(vimWithoutIndent(text))
}

// vimYank copies the yanked text as read, without touching the app, and
// flashes its source. Icons are left out.
func (h *handlerState) vimYank(read string) {
	session := h.vim
	text := session.host.Screen()

	spans, _ := session.machine.Flash()
	session.flash = nil

	if len(spans) > 0 {
		parts := make([]string, 0, len(spans))
		for _, span := range spans {
			parts = append(parts, text.AppText(span[0], span[1]))
		}

		read = strings.Join(parts, "\n")
	}

	for _, span := range spans {
		for _, seg := range lineSegments(text, span[0], span[1]) {
			if r, ok := lineRect(text, seg[0], seg[1]); ok {
				session.flash = append(session.flash, r)
			}
		}
	}

	session.notice = vimCopiedNotice(read)

	session.flashSeq++
	outer, seq := h.outer, session.flashSeq
	time.AfterFunc(vimFlashDuration, func() { outer.clearVimFlash(session, seq) })

	clipboard, logger, parent := h.clipboard, h.logger, h.ctx
	if clipboard == nil {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(parent, vimClipboardTimeout)
		defer cancel()

		err := clipboard.WriteText(ctx, read)
		if err != nil {
			logger.Warn("Failed to copy the yank to the clipboard", zap.Error(err))
		}
	}()
}

// vimCopiedNotice says how much a yank copied.
func vimCopiedNotice(read string) string {
	if lines := strings.Count(strings.TrimSuffix(read, "\n"), "\n") + 1; lines > 1 {
		return "copied " + strconv.Itoa(lines) + " lines"
	}

	return "copied " + strconv.Itoa(utf8.RuneCountInString(read)) + " characters"
}

// clearVimFlash hides a yank's flash if session and seq still match.
func (h *Handler) clearVimFlash(session *vimSession, seq uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.vim != session || session.flashSeq != seq || session.flash == nil {
		return
	}

	session.flash = nil

	h.redrawFrame(h.vimFrame(), "update vim overlay")
}

// vimUndo sends the app its own undo or redo and reads the screen again.
func (h *handlerState) vimUndo(chord string) {
	at := h.vimCursorPoint()

	if h.vimFeed(chord) {
		h.rereadVim(at)
	}
}

// vimScroll scrolls the app under the vim cursor and marks the text stale.
// Scroll goes to the window under the pointer, so a held pointer moves there
// and back. The screen is read off h.mu once it stops moving. The next scroll
// cancels that read.
func (h *handlerState) vimScroll(scroll vimScrollKey) {
	session := h.vim

	// Drop keys within vimScrollSettle of the last scroll, so a held key
	// doesn't outrun the app.
	if time.Since(session.scrolled) < vimScrollSettle {
		return
	}

	session.scrolled = time.Now()
	session.afterScroll = ""

	point := h.vimCursorPoint()
	text := session.host.Screen()

	sideways := scroll.direction == services.ScrollDirectionLeft ||
		scroll.direction == services.ScrollDirectionRight

	step := int(float64(session.shown.Dy()) * scroll.fraction)

	switch {
	case scroll.pixels > 0:
		step = scroll.pixels
	case sideways && scroll.columns > 0:
		step = scroll.columns * text.CellWidth()
	case sideways:
		step = int(float64(session.shown.Dx()) * scroll.fraction)
	case scroll.lines > 0:
		box, _ := text.Box(session.host.Cursor())
		step = scroll.lines * max(box.Dy()*vimLineSpacing/vimHalf, 1)
	}

	held, heldErr := h.actionService.CursorPosition(h.ctx)
	if !session.follow {
		_ = h.actionService.MoveCursorToPoint(h.ctx, point)
	}

	err := h.scrollService.Scroll(h.ctx, scroll.direction, services.ScrollAmountChar, step, 0)
	if err != nil {
		h.logger.Warn("Vim scroll failed", zap.Error(err))
	}

	if !session.follow && heldErr == nil {
		_ = h.actionService.MoveCursorToPoint(h.ctx, held)
	}

	near := point
	if session.stale {
		near = session.staleNear
	}

	if !scroll.stays {
		switch scroll.direction {
		case services.ScrollDirectionDown:
			near.Y -= step
		case services.ScrollDirectionUp:
			near.Y += step
		case services.ScrollDirectionRight:
			near.X -= step
		case services.ScrollDirectionLeft:
			near.X += step
		}
	}

	// The text is from before the scroll, so applyVimRefine drops an accurate
	// read of it.
	session.stale, session.staleNear = true, near
	session.generation++
	session.refined = nil
	session.scrollSeq++

	// Draw before the read starts, so its first capture excludes the moved
	// frame.
	h.cancelYoungRefine()
	h.redrawFrame(h.vimFrame(), "update vim overlay")
	h.readVimAfterScroll()
}

// vimMouseAtCursor runs a mouse action at the vim cursor times times, at most
// vimMaxClicks, so two clicks make a double click. The mode stays open and
// re-reads the screen. A press only redraws, since reading with the button
// down shows the overlay and ends the app's drag.
func (h *handlerState) vimMouseAtCursor(name action.Name, times int) {
	// A move changes nothing on screen, so skip the chain and the read.
	if name == action.NameMoveMouse {
		h.moveToVimCursor()

		return
	}

	clicks := slices.Repeat([]string{string(name)}, min(max(times, 1), vimMaxClicks))
	chain := strings.Join(clicks, ",")

	after := func() { h.startVim(h.vimSessionActivation()) }
	if name == action.NameLeftMouseDown || name == action.NameRightMouseDown ||
		name == action.NameMiddleMouseDown {
		after = func() { h.redrawFrame(h.vimFrame(), "update vim overlay") }
	}

	// Glide the real cursor there first under smooth_cursor and wait for it,
	// or the click's warp makes it jump.
	point := h.vimCursorPoint()
	ctx, cancel := context.WithTimeout(h.ctx, vimGlideLimit)

	err := h.actionService.MoveCursorToPointAndWait(ctx, point)
	if err != nil {
		h.logger.Debug("Vim cursor glide did not land", zap.Error(err))
	}

	cancel()

	h.executeActionAtPoint(&chain, nil, point, true, after)
}
