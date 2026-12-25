package modes

import (
	"cmp"
	"errors"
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
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/domain/screentext"
)

// Keys in vim notation.
const (
	vimReturn vim.Key = "<CR>"
	vimEscape vim.Key = "<Esc>"
	vimCtrlC  vim.Key = "<C-c>"
	// vimTab and vimShiftTab cycle ex commands on the command line.
	vimTab      vim.Key = "\t"
	vimShiftTab vim.Key = "<S-Tab>"
)

// vimControlKeys are the Ctrl chords vim commands use. An open session holds
// them back from the app, along with the keymap's chords. While typing they
// reach the app through the key feed.
const vimControlKeys = "abcdefgilnoprtuvwxy["

// vimMapTimeout is how long keys that start a longer mapping wait before
// running as typed. Vim's timeoutlen.
const vimMapTimeout = time.Second

const (
	// vimMaxCountDigits caps count length. Longer counts could run for
	// minutes under h.mu with the keyboard held.
	vimMaxCountDigits = 4
	// vimMaxCount caps the product of a command's counts (99d99j is 9801).
	vimMaxCount = 9999
	// vimCountBase is the base a count is typed in.
	vimCountBase = 10
	// Scroll distances: line heights for Ctrl+E and Ctrl+Y, fractions of the
	// read region for the rest and for j and k past an edge.
	vimScrollLines    = 2
	vimScrollHalfPage = 0.5
	vimScrollPage     = 0.85
	vimScrollEdge     = 0.33
)

// vimChords lists the Ctrl chords an open session holds back, or none.
func (h *handlerState) vimChords() []string {
	if h.vim == nil {
		return nil
	}

	chords := h.vim.keymap.Chords()
	for _, key := range vimControlKeys {
		chords = append(chords, "Ctrl+"+strings.ToUpper(string(key)))
	}

	slices.Sort(chords)

	return slices.Compact(chords)
}

// handleVimKey runs one key. With nothing pending, Escape leaves the mode,
// unless mapped to <Nop>. Everything else goes to the machine, and what it asks
// of the app runs after.
func (h *handlerState) handleVimKey(key string) {
	session := h.vim

	if session.typing {
		h.handleVimTypingKey(key)

		return
	}

	vimKey, ok := screentext.TypedKey(key, h.typedText)
	if !ok {
		return
	}

	if session.stale {
		if scroll, ok := h.vimEdgeScroll(vimKey); ok {
			h.vimScroll(scroll)

			session.afterScroll = vimKey

			return
		}

		// Any key but Escape or another scroll acts on the text, so read the
		// scrolled screen first. If the read fails, drop the key.
		if vimKey != vimEscape && !h.vimContinuesScroll(vimKey) {
			read := h.readScrolledVim()

			if h.vim != session {
				return
			}

			if !read {
				session.notice = vimNoticeUnread

				h.redrawFrame(h.vimFrame(), "update vim overlay")

				return
			}
		}
	}

	if session.jump != nil {
		h.handleVimJumpKey(vimKey)

		return
	}

	h.handleVimMachineKey(vimKey)
}

// handleVimMachineKey runs a key in vim notation, handling the keys vim mode
// intercepts and feeding the rest to the machine.
func (h *handlerState) handleVimMachineKey(vimKey vim.Key) {
	session := h.vim
	machine := session.machine

	if vimKey == vimTab || vimKey == vimShiftTab {
		if h.vimCompleteEx(vimKey == vimShiftTab) {
			return
		}
	}

	session.completion = nil

	if vimKey == "." && session.lastInsert != nil && !session.repeating &&
		!h.vimMapsKey(vimKey) {
		if count, ok := vimPendingCount(machine); ok || machine.Idle() {
			if ok && !h.feedVim(vimEscape) {
				return
			}

			h.vimRepeatInsert(count)

			return
		}
	}

	if machine.Idle() {
		session.commandKeys = nil

		if vimKey == vimEscape && !h.vimMapsKey(vimKey) {
			h.exitMode()

			return
		}
	}

	// Escape drops keys held for a longer mapping without running them.
	if vimKey == vimEscape && machine.Waiting() {
		h.dropVimHeld()
		h.redrawFrame(h.vimFrame(), "update vim overlay")

		return
	}

	if vimCountTooLong(machine, vimKey) {
		return
	}

	session.commandKeys = append(session.commandKeys, vimKey)

	h.vimStep(vimKey, func() error { return machine.Feed(vimKey) })
}

// vimStep runs step (feeding key, or with no key ending a mapping wait), then
// does what the machine asked of the app.
func (h *handlerState) vimStep(key vim.Key, step func() error) {
	session := h.vim
	machine := session.machine

	line := session.host.Screen().LineOf(session.host.Cursor())

	// The keymap applies only between commands in normal and visual mode, so
	// track held keys and the edge key only then.
	var held []vim.Key

	edge := vim.Key("")

	if key != "" && (machine.Waiting() || vimBareKey(machine)) {
		held = session.keymap.Held(machine.Mode(), session.held, key)
		edge = h.vimEdgeKey(key)
	}

	session.edited, session.edits, session.yank, session.notice = false, nil, "", ""

	if !h.runVim(step) {
		return
	}

	// The keymap guesses from keys alone. The machine maps nothing while a
	// command is pending (after the first g of gg), so clear held then.
	session.held = held
	if !machine.Waiting() {
		session.held = nil
	}

	h.vimAwaitMapping()

	if machine.Mode() == vim.Insert {
		session.insertCommand = slices.Clone(session.commandKeys)
	}

	acts := session.acts
	session.acts = nil

	if len(session.edits) > 0 {
		h.vimApplyEdits(session.edits)

		if len(acts) == 0 || h.vim != session || session.typing {
			return
		}
	}

	if len(acts) > 0 {
		for _, act := range acts {
			act()

			if h.vim != session {
				return
			}
		}

		return
	}

	// A refused change copies nothing, and its notice says why.
	if session.yank != "" && session.notice == "" {
		h.vimYank(session.yank)
	}

	if machine.Mode() == vim.Insert {
		h.vimStartTyping(vimCaretIn(session.host.Screen(), session.host.Cursor()), true)

		return
	}

	if edge != "" && h.vimScrollAtEdge(key, edge, line) {
		return
	}

	h.vimCursorMoved()
}

// vimAwaitMapping restarts the vimMapTimeout wait for keys held for a longer
// mapping. When it fires they run as typed.
func (h *handlerState) vimAwaitMapping() {
	session := h.vim
	session.mapWait++

	if session.mapTimer != nil {
		session.mapTimer.Stop()
		session.mapTimer = nil
	}

	if !session.machine.Waiting() {
		return
	}

	outer, wait := h.outer, session.mapWait
	session.mapTimer = time.AfterFunc(vimMapTimeout, func() { outer.endVimMapWait(session, wait) })
}

// endVimMapWait runs held keys when the mapping wait times out, if session and
// wait still match. Stale text is read first.
func (h *Handler) endVimMapWait(session *vimSession, wait uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.vim != session || session.mapWait != wait || session.jump != nil || session.typing {
		return
	}

	if session.stale {
		read := h.readScrolledVim()

		if h.vim != session {
			return
		}

		if !read {
			h.dropVimHeld()

			session.notice = vimNoticeUnread

			h.redrawFrame(h.vimFrame(), "update vim overlay")

			return
		}
	}

	h.vimStep("", session.machine.Timeout)
}

// vimMapsKey reports whether key, typed next, is mapped or starts a mapping.
func (h *handlerState) vimMapsKey(key vim.Key) bool {
	session := h.vim
	keys := append(slices.Clone(session.held), key)

	return session.keymap.Leads(session.machine.Mode(), keys, func([]vim.Key) bool { return true })
}

// vimEdgeKey returns what key maps to, so a key mapped to j or k scrolls at
// the edge too. Returns key itself when unmapped, and "" when the mapping runs
// more than one key or keys are held without a match.
func (h *handlerState) vimEdgeKey(key vim.Key) vim.Key {
	session := h.vim
	keys := append(slices.Clone(session.held), key)

	if to, ok := session.keymap.Runs(session.machine.Mode(), keys); ok {
		if len(to) == 1 {
			return to[0]
		}

		return ""
	}

	if len(session.held) > 0 {
		return ""
	}

	return key
}

// vimCursorMoved moves the real cursor to the machine's cursor, then swaps in
// a waiting accurate read or redraws.
func (h *handlerState) vimCursorMoved() {
	h.followVimCursor()

	if !h.swapInRefinedVimText() {
		h.redrawFrame(h.vimFrame(), "update vim overlay")
	}
}

// vimInsert is a command that typed into the app, plus what was typed.
type vimInsert struct {
	command []vim.Key
	typed   []string
}

// vimRepeatInsert repeats the last typing command with its text, for . The
// machine never saw the typing. A count replaces the command's own (3. after
// ciw changes three words).
func (h *handlerState) vimRepeatInsert(count int) {
	session := h.vim
	last := session.lastInsert

	command := last.command
	if count > 0 {
		for len(command) > 0 && len(command[0]) == 1 && unicode.IsDigit(rune(command[0][0])) {
			command = command[1:]
		}

		command = slices.Concat(vimCountKeys(count), command)
	}

	// A . inside the replayed command goes to the machine.
	session.repeating = true
	for _, key := range command {
		h.handleVimMachineKey(key)

		if h.vim != session {
			return
		}
	}

	session.repeating = false

	if !session.typing {
		return
	}

	if len(last.typed) > 0 {
		session.eraseOnEscape = false
	}

	h.vimFeed(last.typed...)
	session.typedKeys = last.typed

	h.handleVimTypingKey(keyvocab.KeyNameEscape)
}

// vimPendingCount returns the typed count when that's all the machine holds.
func vimPendingCount(machine *vim.Machine) (int, bool) {
	shown := machine.Shown()
	if shown == "" || strings.TrimFunc(shown, unicode.IsDigit) != "" ||
		machine.Mode() != vim.Normal || machine.Pending() {
		return 0, false
	}

	count, err := strconv.Atoi(shown)

	return count, err == nil
}

// vimCountKeys returns the keys that type count, or none for zero.
func vimCountKeys(count int) []vim.Key {
	if count <= 0 {
		return nil
	}

	keys := make([]vim.Key, 0, vimMaxCountDigits)
	for _, digit := range strconv.Itoa(count) {
		keys = append(keys, vim.Key(digit))
	}

	return keys
}

// feedVim feeds key to the machine, bypassing vimStep, and reports whether the
// session is still open. It clears held once the machine holds nothing.
func (h *handlerState) feedVim(key vim.Key) bool {
	session := h.vim
	if !h.runVim(func() error { return session.machine.Feed(key) }) {
		return false
	}

	if !session.machine.Waiting() {
		session.held = nil
	}

	return true
}

// dropVimHeld drops and returns the keys held for a longer mapping without
// running them, and stops the wait.
func (h *handlerState) dropVimHeld() []vim.Key {
	session := h.vim
	held := session.held

	session.machine.Cancel()
	session.held = nil

	h.vimAwaitMapping()

	return held
}

// startVimJump starts a jump. Held characters were typed after s, so they
// start the query.
func (h *handlerState) startVimJump() {
	session := h.vim
	session.jump = &vimJump{}

	for _, key := range h.dropVimHeld() {
		if utf8.RuneCountInString(string(key)) == 1 {
			session.jump.query += string(key)
		}
	}

	if session.jump.query != "" {
		h.findVimJumpTargets()
	}

	h.redrawFrame(h.vimFrame(), "update vim overlay")
}

// runVim runs step and reports whether the session is still open. A panic is
// recovered and exits the mode, since it would otherwise kill the daemon with
// the keyboard held.
func (h *handlerState) runVim(step func() error) bool {
	failed := false

	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				h.logger.Error("Vim machine failed, leaving vim mode",
					zap.String("panic", fmt.Sprint(recovered)))

				failed = true
			}
		}()

		// Don't log the error. It can quote the search pattern. A derrors
		// refusal (e.g. a change too big) isn't shown by the machine, so the
		// status line shows it.
		err := step()
		if err != nil {
			h.logger.Debug("Vim key failed")

			if _, refused := errors.AsType[*derrors.Error](err); refused &&
				h.vim.machine.Message() == "" {
				h.vim.notice = derrors.Message(err)
			}
		}
	}()

	if failed {
		h.exitMode()

		return false
	}

	return true
}

// vimCountTooLong reports whether digit key would push the command's count
// product past vimMaxCount.
func vimCountTooLong(machine *vim.Machine, key vim.Key) bool {
	if len(key) != 1 || key[0] < '0' || key[0] > '9' {
		return false
	}

	// A digit after a key that takes a character is that character.
	shown := machine.Shown()
	if last, _ := utf8.DecodeLastRuneInString(shown); strings.ContainsRune(vimCharKeys, last) {
		return false
	}

	product, run, register := 1, 0, false

	for _, char := range shown + string(key) {
		switch {
		case register:
			register = false
		case char >= '0' && char <= '9' && (run > 0 || char != '0'):
			run = run*vimCountBase + int(char-'0')
			if product*run > vimMaxCount {
				return true
			}

			continue
		case char == '"':
			register = true
		}

		if run > 0 {
			product, run = product*run, 0
		}
	}

	return false
}

// vimCharKeys take the next key as a character (a register after ", the
// target of f).
const vimCharKeys = `"fFtTrm'` + "`@q"

// handleVimTypingKey sends a key to the app while typing. Escape returns to
// normal mode and re-reads the screen.
func (h *handlerState) handleVimTypingKey(key string) {
	session := h.vim

	if keyvocab.NormalizeKeyForComparison(key) == keyvocab.KeyNameEscape {
		if session.eraseOnEscape {
			h.vimFeed(vimKeyErase)
		}

		session.typing, session.eraseOnEscape = false, false
		session.lastInsert = &vimInsert{command: session.insertCommand, typed: session.typedKeys}

		// Escape can make an edit (dropping an autoindent), and a refused edit
		// would leave the machine in insert mode. Drop it, since the screen is
		// re-read.
		session.edits, session.edited = nil, false

		if !h.feedVim(vimEscape) {
			return
		}

		session.edits, session.edited = nil, false

		generation := session.generation
		h.rereadVim(session.typedAt)

		if h.vim == session && session.generation != generation {
			session.host.SetCursor(
				vimCursorAfterTyping(session.host.Screen(), session.typedAt, session.typedKeys),
			)
			h.redrawFrame(h.vimFrame(), "update vim overlay")
		}

		return
	}

	session.eraseOnEscape = false
	session.typedKeys = append(session.typedKeys, key)

	h.vimFeed(key)
}

// vimCursorAfterTyping returns the last character typed from caret, as vim
// leaves it. If any key was not a character, Space or Backspace, it returns
// the first character typed.
func vimCursorAfterTyping(text *screentext.Text, caret image.Point, keys []string) int {
	// caret sits between characters, so the first typed is just right of it.
	first := text.Nearest(caret.Add(image.Pt(1, 0)))

	length, known := vimTypedLength(keys)
	if !known || length == 0 {
		return first
	}

	end := first
	for end < text.Len() && text.Slice(end, end+1) != "\n" {
		end++
	}

	chars := screentext.Characters(text.Slice(first, end))

	pos := first
	for _, char := range chars[:min(length, len(chars))-1] {
		pos += len(char)
	}

	return pos
}

// vimTypedLength returns how many characters keys left. False for any key but
// a character, Space or Backspace, or a Backspace past the start.
func vimTypedLength(keys []string) (int, bool) {
	length := 0

	for _, key := range keys {
		switch name := keyvocab.NormalizeKeyForComparison(key); {
		case name == keyvocab.KeyNameSpace:
			length++
		case name == keyvocab.KeyNameDelete:
			length--
			if length < 0 {
				return 0, false
			}
		case utf8.RuneCountInString(strings.TrimPrefix(name, "shift+")) == 1:
			length++
		default:
			return 0, false
		}
	}

	return length, true
}

// vimStartTyping hands the keyboard to the app at caret, clicking there first
// when click is set.
func (h *handlerState) vimStartTyping(caret image.Point, click bool) {
	session := h.vim

	if click && !h.vimClick(caret) {
		h.feedVim(vimEscape)

		session.notice = vimNoticeClickFailed

		h.redrawFrame(h.vimFrame(), "update vim overlay")

		return
	}

	session.typing = true
	session.typedAt = caret
	session.typedKeys = nil

	h.redrawFrame(h.vimFrame(), "update vim overlay")
}

// vimJump is an s jump: the query, its matches nearest first, and their
// labels. Matches past the last label get "".
type vimJump struct {
	query   string
	matches [][2]int
	labels  []string
}

// handleVimJumpKey handles an s jump key. A label jumps, Return goes to the
// nearest, Backspace deletes, Escape and Ctrl+C cancel. Other characters extend
// the query. Labels do too until the accurate read finishes, because the fast
// read may miss text such as Chinese.
func (h *handlerState) handleVimJumpKey(key vim.Key) {
	session := h.vim
	jump := session.jump

	switch _, size := utf8.DecodeRuneInString(string(key)); {
	case key == vimEscape || key == vimCtrlC:
		session.jump = nil
	case key == vimReturn:
		if len(jump.matches) > 0 {
			h.vimJumpTo(jump.matches[0][0])

			return
		}

		session.jump = nil
	case key == "<BS>":
		if jump.query == "" {
			session.jump = nil

			break
		}

		_, last := utf8.DecodeLastRuneInString(jump.query)
		jump.query = jump.query[:len(jump.query)-last]

		h.findVimJumpTargets()
	case size != len(key):
		return
	default:
		if index := slices.Index(jump.labels, string(key)); index >= 0 && !session.reading {
			h.vimJumpTo(jump.matches[index][0])

			return
		}

		jump.query += string(key)

		h.findVimJumpTargets()
	}

	h.redrawFrame(h.vimFrame(), "update vim overlay")
}

// vimJumpLabelChars are jump labels in order, nearest match first.
const vimJumpLabelChars = "asdfghjklqwertyuiopzxcvbnm"

// findVimJumpTargets matches the query against the folded screen text
// (screentext.Fold) as a substring or word initials (screentext.Initials),
// smart case. Matches start at a character's spelling start, so en finds no
// 深 (Shen). A query with a non-ASCII character matches only that exact text,
// so á finds no a (screentext.Exact). Labels go nearest first and skip letters
// that would continue a match, so typing more never jumps.
func (h *handlerState) findVimJumpTargets() {
	session := h.vim
	jump := session.jump
	jump.matches, jump.labels = nil, nil

	query, _ := screentext.Fold(jump.query)
	if query == "" {
		return
	}

	screen := session.host.Screen().String()
	haystack, chars := screentext.Fold(screen)
	starts := screentext.WordStarts(haystack)
	exact := screentext.Exact(jump.query)

	ignoreCase := strings.ToLower(jump.query) == jump.query
	if ignoreCase {
		query, haystack = strings.ToLower(query), strings.ToLower(haystack)
	}

	// same reports whether the screen text under a folded match is the query.
	same := func(match [2]int) bool {
		if ignoreCase {
			return strings.EqualFold(screen[match[0]:match[1]], jump.query)
		}

		return screen[match[0]:match[1]] == jump.query
	}

	// taken holds letters that would continue a match (the next letter or the
	// next word start). No label may use them.
	taken := map[rune]bool{}
	continues := func(last int) {
		if last+1 < len(haystack) {
			taken[unicode.ToLower(rune(haystack[last+1]))] = true
		}

		if next := screentext.NextWordStart(haystack, starts, last); next >= 0 {
			taken[unicode.ToLower(rune(haystack[next]))] = true
		}
	}

	// matched holds match starts, so initials don't match there again.
	matched := map[int]bool{}

	for scanFrom := 0; ; {
		found := strings.Index(haystack[scanFrom:], query)
		if found < 0 {
			break
		}

		start, end := scanFrom+found, scanFrom+found+len(query)
		scanFrom = start + 1

		if start > 0 && chars[start] == chars[start-1] {
			continue
		}

		// A match ending inside a character's spelling takes the whole
		// character (sh takes 深).
		match := [2]int{chars[start][0], chars[end-1][1]}
		if exact && !same(match) {
			continue
		}

		jump.matches = append(jump.matches, match)
		matched[start] = true

		continues(end - 1)
	}

	// Word initials match too (sas finds Save As, sz finds 深圳). A match ends
	// at its first landing, and every landing reserves its continuing letters,
	// since sa can continue to sas through the A of As. An exact query has no
	// initials.
	for wordStart := range len(haystack) {
		if exact {
			break
		}

		landed := screentext.Initials(haystack, starts, query, wordStart)
		for _, last := range landed {
			continues(last)
		}

		if len(landed) == 0 || matched[wordStart] {
			continue
		}

		jump.matches = append(jump.matches, [2]int{chars[wordStart][0], chars[landed[0]][1]})
	}

	cursor := session.host.Cursor()
	distance := func(match [2]int) int { return max(match[0]-cursor, cursor-match[0]) }
	slices.SortStableFunc(jump.matches, func(a, b [2]int) int {
		return cmp.Compare(distance(a), distance(b))
	})

	jump.labels = make([]string, len(jump.matches))
	free := []rune(vimJumpLabelChars)

	for index := range jump.matches {
		for len(free) > 0 && taken[free[0]] {
			free = free[1:]
		}

		if len(free) == 0 {
			break
		}

		jump.labels[index] = string(free[0])
		free = free[1:]
	}
}

// vimJumpLabelBox places a match's label over the character after it, or just
// past the line end.
func vimJumpLabelBox(text *screentext.Text, match [2]int) (image.Rectangle, bool) {
	if text.Slice(match[1], min(match[1]+1, text.Len())) != "\n" {
		if box, ok := text.Box(match[1]); ok {
			return box, true
		}
	}

	last, ok := text.Box(match[1] - 1)

	return last.Add(image.Pt(last.Dx(), 0)), ok
}

// vimJumpTo ends the jump and moves to target with the machine's go motion,
// so the column is remembered as after j. The count bypasses the typed count
// cap, since byte offsets can be long.
func (h *handlerState) vimJumpTo(target int) {
	h.vim.jump = nil

	for _, key := range append(vimCountKeys(target+1), vimPlugGo) {
		if !h.feedVim(key) {
			return
		}
	}

	h.vimCursorMoved()
}

// vimScrollKey describes a scroll: direction, distance, and whether the
// cursor keeps its screen position.
type vimScrollKey struct {
	direction services.ScrollDirection
	// Distance in pixels, line heights or characters sideways. When all are
	// zero, fraction of the region.
	pixels   int
	lines    int
	columns  int
	fraction float64
	// stays keeps the cursor at the same screen point, like Ctrl+D.
	stays bool
}

// vimScrollPlugs are the commands that scroll the app, since the whole screen
// is already in view.
var vimScrollPlugs = map[string]vimScrollKey{
	screentext.PlugScrollLineDown: {direction: services.ScrollDirectionDown, lines: vimScrollLines},
	screentext.PlugScrollLineUp:   {direction: services.ScrollDirectionUp, lines: vimScrollLines},
	screentext.PlugScrollHalfDown: {
		direction: services.ScrollDirectionDown, fraction: vimScrollHalfPage, stays: true,
	},
	screentext.PlugScrollHalfUp: {
		direction: services.ScrollDirectionUp, fraction: vimScrollHalfPage, stays: true,
	},
	screentext.PlugScrollPageDown: {
		direction: services.ScrollDirectionDown, fraction: vimScrollPage, stays: true,
	},
	screentext.PlugScrollPageUp: {
		direction: services.ScrollDirectionUp, fraction: vimScrollPage, stays: true,
	},
	screentext.PlugScrollLeft: {
		direction: services.ScrollDirectionLeft, columns: vimSideScrollColumns,
	},
	screentext.PlugScrollRight: {
		direction: services.ScrollDirectionRight, columns: vimSideScrollColumns,
	},
	screentext.PlugScrollHalfLeft: {
		direction: services.ScrollDirectionLeft, fraction: vimScrollHalfPage, stays: true,
	},
	screentext.PlugScrollHalfRight: {
		direction: services.ScrollDirectionRight, fraction: vimScrollHalfPage, stays: true,
	},
}

// vimSideScrollColumns is the default sideways scroll in characters. Vim's 1
// barely moves.
const vimSideScrollColumns = 8

// vimScrollPlug returns key's scroll if it is in vimScrollPlugs.
func vimScrollPlug(key vim.Key) (vimScrollKey, bool) {
	name, isPlug := strings.CutPrefix(string(key), "<Plug>(")
	if !isPlug {
		return vimScrollKey{}, false
	}

	scroll, found := vimScrollPlugs[strings.TrimSuffix(name, ")")]

	return scroll, found
}

// vimCenterLine scrolls the cursor's line to the middle of the region, keeping
// the cursor on its text. Already centered, it only redraws.
func (h *handlerState) vimCenterLine() {
	session := h.vim
	region := session.region

	step := 0
	if box, ok := session.host.Screen().Box(session.host.Cursor()); ok {
		step = box.Min.Y - region.Min.Y - (region.Dy()-box.Dy())/vimHalf
	}

	switch {
	case step > 0:
		h.vimScroll(vimScrollKey{direction: services.ScrollDirectionDown, pixels: step})
	case step < 0:
		h.vimScroll(vimScrollKey{direction: services.ScrollDirectionUp, pixels: -step})
	default:
		h.redrawFrame(h.vimFrame(), "update vim overlay")
	}
}

// vimScrollAtEdge scrolls the app when edge (key after the keymap) is a j or k
// that hit the edge of the read text. The cursor moves the line after the
// re-read. Reports whether it scrolled.
func (h *handlerState) vimScrollAtEdge(key, edge vim.Key, lineBefore int) bool {
	session := h.vim
	text := session.host.Screen()
	line := text.LineOf(session.host.Cursor())

	var scroll vimScrollKey

	switch {
	case (edge == "j" || edge == "<Down>") && line == lineBefore && line == text.Lines()-1:
		scroll = vimScrollKey{direction: services.ScrollDirectionDown, fraction: vimScrollEdge}
	case (edge == "k" || edge == "<Up>") && line == lineBefore && line == 0:
		scroll = vimScrollKey{direction: services.ScrollDirectionUp, fraction: vimScrollEdge}
	default:
		return false
	}

	h.vimScroll(scroll)

	// Move the line after the re-read.
	if session.stale {
		session.afterScroll = key
	}

	return true
}

// vimCompleteEx cycles the : line through ex commands starting with the typed
// name, backwards with back, then back to the name. Only while just a name is
// typed. Reports whether it took the key.
func (h *handlerState) vimCompleteEx(back bool) bool {
	session := h.vim
	machine := session.machine
	completion := session.completion

	if completion == nil {
		typed, ok := strings.CutPrefix(machine.Line(), ":")
		if !ok || machine.Mode() != vim.Cmdline || strings.TrimFunc(typed, unicode.IsLetter) != "" {
			return false
		}

		completion = &vimCompletion{typed: typed}

		for _, name := range vimExNames() {
			if strings.HasPrefix(name, typed) {
				completion.matches = append(completion.matches, name)
			}
		}

		// No match, so Tab does nothing, as in vim.
		if len(completion.matches) == 0 {
			return true
		}

		completion.at = len(completion.matches)
		session.completion = completion
	}

	slots := len(completion.matches) + 1
	if back {
		completion.at = (completion.at + slots - 1) % slots
	} else {
		completion.at = (completion.at + 1) % slots
	}

	line := completion.typed
	if completion.at < len(completion.matches) {
		line = completion.matches[completion.at]
	}

	machine.SetLine(line)
	h.redrawFrame(h.vimFrame(), "update vim overlay")

	return true
}

// vimBareKey reports whether the next key starts a command, with at most a
// count before it, in normal or visual mode. A j after f or on the command
// line is text and never scrolls.
func vimBareKey(machine *vim.Machine) bool {
	mode := machine.Mode()

	return (mode == vim.Normal || mode == vim.Visual) && !machine.Pending() &&
		strings.TrimFunc(machine.Shown(), unicode.IsDigit) == ""
}

// vimEdgeScroll returns the scroll for a repeated edge j or k while the text
// is stale, so holding it scrolls without a read each time.
func (h *handlerState) vimEdgeScroll(key vim.Key) (vimScrollKey, bool) {
	if key != h.vim.afterScroll {
		return vimScrollKey{}, false
	}

	switch h.vimEdgeKey(key) {
	case "j", "<Down>":
		return vimScrollKey{direction: services.ScrollDirectionDown, fraction: vimScrollEdge}, true
	case "k", "<Up>":
		return vimScrollKey{direction: services.ScrollDirectionUp, fraction: vimScrollEdge}, true
	default:
		return vimScrollKey{}, false
	}
}

// vimContinuesScroll reports whether key, after the held keys, runs an app
// scroll or starts a mapping to one (the z of zl), so no read is needed.
func (h *handlerState) vimContinuesScroll(key vim.Key) bool {
	session := h.vim
	machine := session.machine

	if !machine.Waiting() && !vimBareKey(machine) {
		return false
	}

	keys := append(slices.Clone(session.held), key)

	return session.keymap.Leads(machine.Mode(), keys, func(to []vim.Key) bool {
		if len(to) != 1 {
			return false
		}

		_, ok := vimScrollPlug(to[0])

		return ok
	})
}
