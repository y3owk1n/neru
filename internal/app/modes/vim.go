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

	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/screentext"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	// vimRefineTimeout bounds the accurate read after activation, counted from
	// when the vision port has prepared it.
	vimRefineTimeout = 30 * time.Second
	// vimSettleDelay gives the app time to redraw before a re-read.
	vimSettleDelay = 80 * time.Millisecond
	// vimHalf halves a size to find a middle.
	vimHalf = 2
)

// vimRefineLetFinish is the age past which a newer screen no longer cancels an
// accurate read. A warm read takes under a second. Letting old ones finish
// means a constantly changing screen still gets one.
const vimRefineLetFinish = 1500 * time.Millisecond

// vimSession is an open vim mode: the text read off the screen, the machine
// moving a cursor over it, and the activation's options.
type vimSession struct {
	machine *vim.Machine
	host    *screentext.Host
	region  image.Rectangle // what was read, global
	// shown is the overlay's region, global. It is region plus the status bar
	// strip below it, which vim doesn't read.
	shown image.Rectangle

	scope  string
	follow bool

	// completion is Tab cycling ex commands, nil after any other key.
	completion *vimCompletion

	// What a key asked of the app, run in order after Feed returns, since the
	// machine is mid-key when it calls back. One mapping can run several.
	acts  []func()
	edits []vim.Edit
	// before is the on-screen text the edit offsets refer to.
	before *screentext.Text
	yank   string
	// edited means this key already produced edits. A second batch (from a
	// count or macro) would hit moved offsets, so it is refused.
	edited bool

	// typing is insert mode. Keys go to the app until Escape.
	typing bool
	// typedAt is where typing began.
	typedAt image.Point
	// eraseOnEscape means a change's text is still selected in the app. The
	// first typed key replaces it, Escape before that erases it.
	eraseOnEscape bool

	// generation counts reads, so a late accurate read of an older screen is
	// dropped. reading is true until the accurate read finishes. refined holds it
	// while the machine is mid-command. fastLines are the last fast read's
	// lines, reused where the accurate read would match.
	generation uint64
	reading    bool
	refined    *screentext.Text
	fastLines  [][]ports.TextPiece
	// refining is an accurate read in flight. One runs at a time. preparing
	// is set while the vision port prepares, and the overlay shows it.
	refining  bool
	preparing bool
	// refineCancel stops the read in flight, started at refineStarted.
	refineCancel  context.CancelFunc
	refineStarted time.Time

	// scrolled is when the last scroll started. stale is set from a scroll
	// until the re-read, and staleNear is where the cursor's text went.
	// afterScroll is an edge j or k still owed a cursor move. scrollSeq tells
	// a scrolled read whether a newer scroll came, readCancel stops it, and
	// readDone closes once it stops capturing and recognizing.
	scrolled    time.Time
	stale       bool
	staleNear   image.Point
	afterScroll vim.Key
	scrollSeq   uint64
	readCancel  context.CancelFunc
	readDone    <-chan struct{}

	jump *vimJump

	// commandKeys are the current command's keys, insertCommand the command
	// that started typing, typedKeys the keys typed into the app. lastInsert
	// pairs them for . since the machine never saw the typing.
	commandKeys   []vim.Key
	insertCommand []vim.Key
	typedKeys     []string
	lastInsert    *vimInsert
	repeating     bool

	// keymap is the machine's mappings, held the keys waiting on a longer
	// mapping. mapTimer runs them as typed after vimMapTimeout, and mapWait
	// tells it whether a key came since.
	keymap   screentext.Keymap
	held     []vim.Key
	mapTimer *time.Timer
	mapWait  uint64

	// flash marks the last yank's source briefly. notice is the status bar
	// text until the next key. flashSeq tells the timer if a later yank
	// replaced it.
	flash    []image.Rectangle
	flashSeq uint64
	notice   string
}

// startVim reads the screen and opens vim mode over it. Re-activated while
// open, it re-reads and keeps the machine, so registers, macros and the last
// search carry over and the cursor stays nearest where it was.
func (h *handlerState) startVim(activation modecmd.Activation) {
	isRefresh := h.appState.CurrentMode() == domain.ModeVim && h.vim != nil
	start := time.Now()

	_, activated := h.activateModeBase(
		domain.ModeNameVim,
		h.config.Vim.Enabled,
		action.TypeMoveMouse,
		"",
	)
	if !activated {
		h.abandonVim(isRefresh)

		return
	}

	if isRefresh {
		h.stopIndicatorPolling()
	} else {
		// Keep the keyboard across the switch. Release at return if no mode is
		// entered.
		defer h.exitModeForTransition()()
	}

	// Refuse before asking permission if the platform can't read lines. An
	// empty region captures nothing.
	_, _, probeErr := h.readVimText(image.Rectangle{})
	if derrors.IsNotSupported(probeErr) {
		h.logger.Warn("Vim mode cannot read the screen here", zap.Error(probeErr))
		h.activationRefusal = probeErr
		h.abandonVim(isRefresh)

		return
	}

	if h.system != nil && !h.system.CheckScreenCapturePermission(h.ctx) {
		// The dialog blocks, so ask off h.mu and abandon. The user retries
		// after granting and restarting Neru.
		h.logger.Warn("Vim mode needs the screen recording permission")
		h.activationRefusal = derrors.New(derrors.CodeActionFailed,
			"vim mode needs the screen recording permission, restart Neru after granting it")

		system, ctx := h.system, h.ctx
		go system.RequestScreenCapturePermission(ctx)

		h.abandonVim(isRefresh)

		return
	}

	screen := h.vimScreen()
	h.setScreenBounds(screen)

	scope := h.resolveCaptureScope(domain.ModeNameVim, activation, &h.config.Vim)
	shown := h.captureStart(domain.ModeNameVim, screen, scope)
	region := h.vimReadRegion(shown)

	if isRefresh {
		h.stopScrolledRead()
	}

	text, lines, err := h.readVimText(region)
	if err != nil {
		if derrors.IsNotSupported(err) {
			h.logger.Warn("Vim mode cannot read the screen here", zap.Error(err))
			h.activationRefusal = err
		} else {
			h.logger.Error("Failed to read the screen for vim", zap.Error(err))
		}

		h.abandonVim(isRefresh)

		return
	}

	if text.Len() == 0 {
		h.logger.Warn("No text found on screen for vim")
		h.abandonVim(isRefresh)

		return
	}

	if isRefresh {
		h.replaceVimText(text, text.Nearest(h.vimCursorPoint()))
		h.vim.region = region
		h.vim.jump = nil
	} else {
		h.vim = h.newVimSession(text, region)
	}

	h.vim.shown = shown
	h.vim.scope = scope
	h.vim.generation++
	h.vim.reading = h.vision != nil
	h.vim.refined = nil
	h.vim.fastLines = lines
	h.vim.stale, h.vim.afterScroll = false, ""
	h.applyVimActivation(activation, isRefresh)

	if isRefresh {
		h.showFrame(h.vimFrame(), "show vim overlay")
	} else {
		// Show before entering, so a backend that can't draw refuses the
		// activation and doesn't hold the keyboard over nothing.
		showErr := h.showFrameResult(h.vimFrame(), "show vim overlay")
		if showErr != nil {
			h.vim = nil
			h.abandonVim(false)
			h.clearOverlayFrame()
			h.activationRefusal = showErr

			return
		}

		h.enterMode(domain.ModeVim)
	}

	h.followVimCursor()

	h.logger.Info("Vim mode activated",
		zap.Duration("elapsed", time.Since(start)),
		zap.Int("line_count", text.Lines()),
		zap.String("scope", scope))

	h.startIndicatorPolling(domain.ModeVim)
	h.refineVim()
}

// abandonVim gives up an activation. A refresh also exits, or the overlay
// would show stale text. Otherwise there is no session whose exit would drop
// the frame just read.
func (h *handlerState) abandonVim(isRefresh bool) {
	if isRefresh {
		h.exitMode()

		return
	}

	if h.vision != nil {
		h.vision.ForgetLastRead()
	}
}

// vimScreen returns the active screen, or the stored bounds if the platform
// can't say.
func (h *handlerState) vimScreen() image.Rectangle {
	if h.system == nil {
		return h.screenBounds
	}

	bounds, err := h.system.ScreenBounds(h.ctx)
	if err != nil {
		if !derrors.IsNotSupported(err) {
			h.logger.Warn("Failed to get screen bounds for vim", zap.Error(err))
		}

		return h.screenBounds
	}

	return bounds
}

// vimReadRegion returns shown minus the status bar strip. The bar hides that
// text anyway, and skipping it keeps a Linux capture from hiding the bar.
func (h *handlerState) vimReadRegion(shown image.Rectangle) image.Rectangle {
	if h.overlayPort == nil {
		return shown
	}

	bar := h.overlayPort.VimStatusBar(shown)
	if bar.Empty() || bar.Min.Y <= shown.Min.Y {
		return shown
	}

	return image.Rect(shown.Min.X, shown.Min.Y, shown.Max.X, bar.Min.Y)
}

// readVimText reads region with the fast recognizer, bounded by HintTimeout,
// and returns the text and its source lines.
func (h *handlerState) readVimText(
	region image.Rectangle,
) (*screentext.Text, [][]ports.TextPiece, error) {
	if h.vision == nil {
		return nil, nil, derrors.New(
			derrors.CodeNotSupported,
			"no vision port to read the screen with",
		)
	}

	ctx, cancel := context.WithTimeout(h.ctx, HintTimeout)
	defer cancel()

	lines, err := h.vision.ReadLines(ctx, region, ports.TextFast)
	if err != nil {
		return nil, nil, err
	}

	return screentext.New(vimWords(lines, region)), lines, nil
}

// refineVim re-reads with the accurate recognizer off h.mu and swaps the text
// in when the read finishes. Where it would match the fast read, the fast
// lines are reused and only icons are looked for. One read runs at a time. A
// new request cancels a young read (cancelYoungRefine) and starts after it.
func (h *handlerState) refineVim() {
	if h.vision == nil {
		return
	}

	if h.vim.refining {
		h.cancelYoungRefine()

		return
	}

	h.startRefine()
}

// startRefine starts the accurate read of the session's last fast read.
func (h *handlerState) startRefine() {
	session := h.vim
	session.refining = true
	session.refineStarted = time.Now()

	vision, parent, outer := h.vision, h.ctx, h.outer
	generation, region, fastLines := session.generation, session.region, session.fastLines

	ctx, cancel := context.WithCancel(parent)
	session.refineCancel = cancel

	ready := vision.PrepareAccurateRead()
	select {
	case <-ready:
		session.preparing = false
	default:
		session.preparing = true

		h.redrawFrame(h.vimFrame(), "update vim overlay")
	}

	waits := session.preparing

	go func() {
		defer cancel()

		select {
		case <-ready:
		case <-ctx.Done():
			outer.applyVimRefine(session, generation, region, nil, nil, ctx.Err())

			return
		}

		if waits {
			outer.endVimRefineWait(session, generation)
		}

		readCtx, stop := context.WithTimeout(ctx, vimRefineTimeout)
		defer stop()

		lines, err := fastLines, error(nil)
		if vision.AccurateReadDiffers() {
			lines, err = vision.ReadLines(readCtx, region, ports.TextAccurate)
		}

		// The segment detector finds icons. On failure keep the text without
		// them.
		icons, iconErr := vision.DetectSegmentsAsRead(readCtx, region, vimIconTargets)
		if iconErr != nil {
			icons = nil
		}

		outer.applyVimRefine(session, generation, region, lines, icons, err)
	}()
}

// cancelYoungRefine cancels the accurate read in flight if it is still
// preparing or younger than vimRefineLetFinish. Preparation keeps running.
// Cancel stops a yomi read and the icon pass.
func (h *handlerState) cancelYoungRefine() {
	session := h.vim
	if session.refining &&
		(session.preparing || time.Since(session.refineStarted) < vimRefineLetFinish) {
		session.refineCancel()
	}
}

// endVimRefineWait clears the preparing notice and restarts the read's age,
// so cancelYoungRefine measures time spent reading.
func (h *Handler) endVimRefineWait(session *vimSession, generation uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.vim != session || session.generation != generation || !session.preparing {
		return
	}

	session.preparing = false
	session.refineStarted = time.Now()

	h.redrawFrame(h.vimFrame(), "update vim overlay")
}

// applyVimRefine stores an accurate read and swaps it in once the machine is
// between commands. A read for a closed session is dropped. One for an older
// screen is dropped and the current screen is refined instead.
func (h *Handler) applyVimRefine(
	session *vimSession,
	generation uint64,
	region image.Rectangle,
	lines [][]ports.TextPiece,
	icons []*element.Element,
	err error,
) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.vim != session {
		return
	}

	session.refining, session.preparing, session.refineCancel = false, false, nil

	if session.generation != generation {
		if !session.stale {
			h.refineVim()
		}

		return
	}

	session.reading = false

	if err != nil {
		h.logger.Debug("Accurate vim read failed", zap.Error(err))
	} else {
		words := vimWords(lines, region)
		if text := screentext.New(
			append(words, vimIcons(icons, words, region)...),
		); text.Len() > 0 {
			session.refined = text
		}
	}

	if !h.swapInRefinedVimText() {
		h.redrawFrame(h.vimFrame(), "update vim overlay")
	}
}

// swapInRefinedVimText swaps in a waiting accurate read when no command is
// half typed and no typing is under way. An open jump re-matches. Reports
// whether it redrew.
func (h *handlerState) swapInRefinedVimText() bool {
	session := h.vim
	if session.refined == nil || !session.machine.Idle() || session.typing {
		return false
	}

	text := session.refined
	session.refined = nil

	h.replaceVimText(text, text.Nearest(h.vimCursorPoint()))

	if session.jump != nil {
		h.findVimJumpTargets()
	}

	h.redrawFrame(h.vimFrame(), "update vim overlay")

	return true
}

// rereadVim re-reads the screen after vimSettleDelay.
func (h *handlerState) rereadVim(near image.Point) {
	time.Sleep(vimSettleDelay)
	h.readVimAgain(near)
}

// readVimAfterScroll reads the scrolled screen off h.mu once it stops moving
// (ReadLinesOnceChanged) and applies it through applyScrolledVim. The next scroll
// cancels it. A key that needs the text reads it itself (readScrolledVim).
func (h *handlerState) readVimAfterScroll() {
	session := h.vim

	previous := h.cancelScrolledRead()

	vision, outer, region, seq := h.vision, h.outer, session.region, session.scrollSeq

	ctx, cancel := context.WithTimeout(h.ctx, HintTimeout)
	done := make(chan struct{})
	session.readCancel, session.readDone = cancel, done

	go func() {
		defer cancel()

		// Wait for the previous read. KDE's screen cast refuses a second
		// capture.
		if previous != nil {
			<-previous
		}

		lines, err := vision.ReadLinesOnceChanged(ctx, region)

		close(done)
		outer.applyScrolledVim(session, seq, lines, err)
	}()
}

// applyScrolledVim applies the read for scroll seq. Dropped if the session
// closed, another scroll came, or a key already read the screen.
func (h *Handler) applyScrolledVim(
	session *vimSession,
	seq uint64,
	lines [][]ports.TextPiece,
	err error,
) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.vim != session || !session.stale || session.scrollSeq != seq {
		return
	}

	h.finishScrolledVim(lines, err)
}

// readScrolledVim reads the scrolled screen now, under h.mu, for a key that
// acts on the text. It cancels the running read.
func (h *handlerState) readScrolledVim() bool {
	session := h.vim

	h.stopScrolledRead()

	ctx, cancel := context.WithTimeout(h.ctx, HintTimeout)
	defer cancel()

	lines, err := h.vision.ReadLinesOnceChanged(ctx, session.region)

	return h.finishScrolledVim(lines, err)
}

// finishScrolledVim applies the scrolled read and runs a pending edge j or k.
// False if the read found nothing.
func (h *handlerState) finishScrolledVim(lines [][]ports.TextPiece, err error) bool {
	session := h.vim

	var text *screentext.Text
	if err == nil {
		text = screentext.New(vimWords(lines, session.region))
	}

	// Nothing read, so stay stale and the next key reads again.
	if err != nil || text.Len() == 0 {
		h.logger.Debug("Vim read after a scroll found nothing", zap.Error(err))

		return false
	}

	key := session.afterScroll
	session.stale, session.afterScroll = false, ""

	h.applyVimRead(session.staleNear, text, lines, nil)

	// Skip the move if keys are held for a mapping, since they came after it.
	if key != "" && h.vim == session && !session.machine.Waiting() && h.feedVim(key) {
		h.followVimCursor()
		h.redrawFrame(h.vimFrame(), "update vim overlay")
	}

	return true
}

// vimNoticeUnread is the status notice when a key is dropped because the
// scrolled screen couldn't be read.
const vimNoticeUnread = "could not read the screen after the scroll"

// cancelScrolledRead cancels the scrolled read in flight and returns a channel
// that closes once it stops, or nil if none was running.
func (h *handlerState) cancelScrolledRead() <-chan struct{} {
	session := h.vim
	if session.readCancel == nil {
		return nil
	}

	session.readCancel()

	done := session.readDone
	session.readCancel, session.readDone = nil, nil

	return done
}

// stopScrolledRead cancels the scrolled read and waits for it to stop, for a
// caller about to capture. A canceled capture can still hold KDE's screen
// cast. Safe under h.mu since the read closes readDone before taking h.mu. The
// wait lasts at most one capture or recognition step.
func (h *handlerState) stopScrolledRead() {
	if done := h.cancelScrolledRead(); done != nil {
		<-done
	}
}

// readVimAgain reads the screen again with the cursor nearest near.
func (h *handlerState) readVimAgain(near image.Point) {
	text, lines, err := h.readVimText(h.vim.region)
	h.applyVimRead(near, text, lines, err)
}

// replaceVimText swaps in a new read with the cursor at pos. Visual mode ends
// first, since its anchor is an offset into the old text.
func (h *handlerState) replaceVimText(text *screentext.Text, pos int) {
	if h.vim.machine.Mode() == vim.Visual {
		h.feedVim(vimEscape)
	}

	h.vim.host.Replace(text, pos)
}

// applyVimRead swaps in a read with the cursor nearest near and starts a new
// accurate read.
func (h *handlerState) applyVimRead(
	near image.Point,
	text *screentext.Text,
	lines [][]ports.TextPiece,
	err error,
) {
	session := h.vim

	if err != nil || text.Len() == 0 {
		h.logger.Debug("Vim read after acting on the app found nothing", zap.Error(err))
		h.redrawFrame(h.vimFrame(), "update vim overlay")

		return
	}

	h.replaceVimText(text, text.Nearest(near))

	session.generation++
	session.reading = true
	session.refined = nil
	session.fastLines = lines

	h.followVimCursor()
	h.redrawFrame(h.vimFrame(), "update vim overlay")
	h.refineVim()
}

// vimWords joins pieces sharing a word number into words. A piece is a word,
// or one character when the bridge measured glyphs. Pieces centered outside
// region are dropped.
func vimWords(lines [][]ports.TextPiece, region image.Rectangle) []screentext.Word {
	var words []screentext.Word

	for index, line := range lines {
		var word *screentext.Word

		exact, number := true, -1

		for _, piece := range line {
			if !region.Empty() &&
				!piece.Bounds.Min.Add(piece.Bounds.Size().Div(vimHalf)).In(region) {
				continue
			}

			if word == nil || piece.Word != number {
				if word != nil {
					words = append(words, finishVimWord(*word, exact))
				}

				word = &screentext.Word{
					Bounds:      piece.Bounds,
					Background:  piece.Background,
					Line:        index + 1,
					BorderAbove: piece.BorderAbove,
					BorderBelow: piece.BorderBelow,
				}
				exact, number = true, piece.Word
			}

			chars := len(screentext.Characters(piece.Text))
			word.Text += piece.Text
			word.Bounds = word.Bounds.Union(piece.Bounds)

			// Only a single character piece gives that character's box.
			for range chars {
				word.Boxes = append(word.Boxes, piece.Bounds)
			}

			if chars != 1 {
				exact = false
			}
		}

		if word != nil {
			words = append(words, finishVimWord(*word, exact))
		}
	}

	return words
}

// vimIconTargets asks the segment detector for controls, icons and pictures,
// skipping text.
var vimIconTargets = configpkg.HintsSegmentConfig{Targets: domain.SegmentTargetsControls}

const (
	// vimIconMaxSize is the largest icon side, in points. Bigger shapes are
	// panels or pictures.
	vimIconMaxSize = 160
	// vimIconMaxTextShare is the most a shape may be covered by words, in
	// percent. Past it, it's a button around them.
	vimIconMaxTextShare = 20
	// vimPercent turns a share into percent.
	vimPercent = 100
)

// vimIcons keeps detected shapes that are icons: in region, within
// vimIconMaxSize, and not mostly covered by words.
func vimIcons(
	elements []*element.Element,
	words []screentext.Word,
	region image.Rectangle,
) []screentext.Word {
	var icons []screentext.Word

	for _, candidate := range elements {
		bounds := candidate.Bounds()
		if bounds.Empty() || !candidate.Center().In(region) ||
			bounds.Dx() > vimIconMaxSize || bounds.Dy() > vimIconMaxSize {
			continue
		}

		covered := 0
		for _, word := range words {
			overlap := bounds.Intersect(word.Bounds).Size()
			covered += overlap.X * overlap.Y
		}

		area := bounds.Dx() * bounds.Dy()
		if covered*vimPercent > area*vimIconMaxTextShare {
			continue
		}

		icons = append(icons, screentext.Icon(bounds))
	}

	return icons
}

// finishVimWord drops a word's boxes unless every piece was one character.
func finishVimWord(word screentext.Word, exact bool) screentext.Word {
	if !exact {
		word.Boxes = nil
	}

	return word
}

// newVimSession puts the cursor nearest the pointer and wires the machine's
// operators, ex commands and edits to the app.
func (h *handlerState) newVimSession(text *screentext.Text, region image.Rectangle) *vimSession {
	pos := 0

	pointer, err := h.actionService.CursorPosition(h.ctx)
	if err == nil {
		pos = text.Nearest(pointer)
	}

	session := &vimSession{region: region}
	session.host = screentext.NewHost(text, pos, func(s string) { session.yank = s })
	session.machine = screentext.NewMachine(session.host)

	session.machine.Operator(screentext.OperatorDrag, 0,
		func(_ vim.Text, start, end int, _ bool, _ []string) []vim.Edit {
			session.queue(func() {
				h.vimDragRange(start, end)
				h.exitMode()
			})

			return nil
		})

	session.host.Ex = func(line string) error {
		command, arg, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, ":")), " ")
		arg = strings.TrimSpace(arg)

		if command == "q" || command == "quit" {
			if arg != "" {
				return screentext.ErrNotACommand
			}

			session.queue(h.exitMode)

			return nil
		}

		if name, ok := vimExMouse[command]; ok && arg == "" {
			session.queue(func() { h.vimMouseAtCursor(name, 1) })

			return nil
		}

		button, ok := vimExClicks[command]
		if !ok {
			return screentext.ErrNotACommand
		}

		times := 1

		if arg != "" {
			n, err := strconv.Atoi(arg)
			if err != nil || n < 1 {
				return errVimClickCount
			}

			times = n
		}

		session.queue(func() { h.vimMouseAtCursor(button, times) })

		return nil
	}

	session.host.OnApply = func(edits []vim.Edit, _ string) error {
		if session.edited {
			return errVimOneEdit
		}

		// Edits reach the app as typed keys, so refuse untypeable text before
		// the machine changes anything.
		typed := 0

		for _, edit := range edits {
			keys, typeable := vimEditKeys(edit.Text)
			if !typeable {
				return errVimUntypeable
			}

			typed += len(keys)
		}

		if len(edits) > vimMaxEdits ||
			vimEditRunes(session.host.Screen(), edits)+typed > vimMaxEditKeys {
			return errVimTooBig
		}

		session.edited = true
		session.edits = append(session.edits[:0], edits...)
		session.before = session.host.Screen()

		return nil
	}

	// If typed keys can't reach the app, refuse every change up front.
	if gate, ok := h.keyFeed.(ports.KeyFeedGate); ok {
		session.host.CanEdit = gate.ReachesApp
	}

	// Called once per count, so 3u undoes three times in the app.
	session.host.OnUndo = func() { session.queue(func() { h.vimUndo(vimKeyUndo) }) }
	session.host.OnRedo = func() { session.queue(func() { h.vimUndo(vimKeyRedo) }) }

	h.addVimPlugs(session)

	user := screentext.Keymap{
		vim.Normal: h.config.Vim.Keymaps.Normal,
		vim.Visual: h.config.Vim.Keymaps.Visual,
	}
	session.keymap = screentext.DefaultKeymap().With(user)
	user.Apply(session.machine)

	return session
}

// queue adds act to the key's actions. Past vimMaxActs it is refused with a
// notice.
func (s *vimSession) queue(act func()) {
	if len(s.acts) >= vimMaxActs {
		s.notice = derrors.Message(errVimTooBig)

		return
	}

	s.acts = append(s.acts, act)
}

// addVimPlugs registers vim mode's <Plug> commands. Each queues its action to
// run after the key.
func (h *handlerState) addVimPlugs(session *vimSession) {
	plug := func(name string, run func(count int)) {
		session.machine.Command(name, func(_ vim.Text, _, count int) ([]vim.Edit, string) {
			session.queue(func() { run(count) })

			return nil, ""
		})
	}

	plug(screentext.PlugJump, func(int) { h.startVimJump() })
	plug(screentext.PlugReadScreen, func(int) { h.startVim(h.vimSessionActivation()) })
	plug(screentext.PlugCenterLine, func(int) {
		h.followVimCursor()
		h.vimCenterLine()
	})

	// A count clicks that many times (2gc double clicks).
	for name, button := range vimMousePlugs {
		plug(name, func(count int) { h.vimMouseAtCursor(button, count) })
	}

	// A count scrolls that many characters sideways (3zl).
	for name, scroll := range vimScrollPlugs {
		plug(name, func(count int) {
			counted := scroll
			if count > 0 && counted.columns > 0 {
				counted.columns = count
			}

			h.vimScroll(counted)
		})
	}

	// Jumps land with go, the machine's byte motion, bypassing mappings.
	session.machine.Command(vimPlugGoName, func(vim.Text, int, int) ([]vim.Edit, string) {
		return nil, "go"
	})
}

// vimMaxActs caps the actions one key (a mapping or macro) may queue. Each can
// click and read the screen with the keyboard held.
const vimMaxActs = 8

// vimPlugGoName is vim mode's internal go command, and vimPlugGo its key.
const (
	vimPlugGoName         = "neru-go"
	vimPlugGo     vim.Key = "<Plug>(" + vimPlugGoName + ")"
)

var (
	// errVimOneEdit refuses a second batch of edits in one key.
	errVimOneEdit = derrors.New(derrors.CodeInvalidInput, "one edit at a time, the screen moved")
	// errVimTooBig refuses an edit that would take seconds with the keyboard
	// held.
	errVimTooBig = derrors.New(derrors.CodeInvalidInput, "too much to change at once")
	// errVimUntypeable refuses text with a character vim mode can't type,
	// such as non-ASCII letters.
	errVimUntypeable = derrors.New(
		derrors.CodeInvalidInput,
		"the text has a character vim mode cannot type",
	)
	// errVimClickCount refuses a click command with a bad count.
	errVimClickCount = derrors.New(
		derrors.CodeInvalidInput,
		"a click takes a number, as :leftclick 2",
	)
)

const (
	// vimMaxEdits caps the places one command may change (e.g. :s/a/b/g).
	vimMaxEdits = 64
	// vimMaxEditKeys caps keys one command sends, one per selected character
	// plus one per typed character.
	vimMaxEditKeys = 2000
)

// vimEditRunes counts the characters the app would select to make edits.
func vimEditRunes(text *screentext.Text, edits []vim.Edit) int {
	count := 0
	for _, e := range edits {
		count += text.AppChars(e.Start, e.End)
	}

	return count
}

// vimMaxClicks caps a click count, enough for a triple click.
const vimMaxClicks = 3

// vimMousePlugs map the commands that act at the cursor to their actions.
var vimMousePlugs = map[string]action.Name{
	screentext.PlugLeftClick:   action.NameLeftClick,
	screentext.PlugRightClick:  action.NameRightClick,
	screentext.PlugMiddleClick: action.NameMiddleClick,
	screentext.PlugMoveMouse:   action.NameMoveMouse,
}

// vimExClicks map click ex commands to buttons. :leftclick 2 double clicks.
var vimExClicks = map[string]action.Name{
	"leftclick":   action.NameLeftClick,
	"rightclick":  action.NameRightClick,
	"middleclick": action.NameMiddleClick,
}

// vimExMouse map single mouse ex commands to actions. A motion between a down
// and an up drags.
var vimExMouse = map[string]action.Name{
	"movemouse":  action.NameMoveMouse,
	"leftdown":   action.NameLeftMouseDown,
	"leftup":     action.NameLeftMouseUp,
	"rightdown":  action.NameRightMouseDown,
	"rightup":    action.NameRightMouseUp,
	"middledown": action.NameMiddleMouseDown,
	"middleup":   action.NameMiddleMouseUp,
}

// vimExNames returns the sorted ex commands Tab completes. Symbol commands
// such as && are left out.
func vimExNames() []string {
	names := []string{"q", "quit"}

	for name := range vimExClicks {
		names = append(names, name)
	}

	for name := range vimExMouse {
		names = append(names, name)
	}

	for _, command := range vim.Commands() {
		if strings.TrimFunc(command.Name, unicode.IsLetter) == "" {
			names = append(names, command.Name)
		}
	}

	slices.Sort(names)

	return slices.Compact(names)
}

// applyVimActivation stores the activation's options. A refresh keeps any
// option it leaves unset.
func (h *handlerState) applyVimActivation(activation modecmd.Activation, isRefresh bool) {
	session := h.vim

	if !isRefresh || activation.CursorFollowSelection != nil {
		session.follow = resolveCursorFollowSelection(activation.CursorFollowSelection)
	}
}

// vimSessionActivation re-reads the screen for the open session with its
// original scope.
func (h *handlerState) vimSessionActivation() modecmd.Activation {
	scope := h.vim.scope

	return modecmd.Activation{Mode: domain.ModeVim, CaptureScope: &scope}
}

// lineRect returns the box around the bytes [start, end) on start's line.
func lineRect(text *screentext.Text, start, end int) (image.Rectangle, bool) {
	first, ok := text.Box(start)
	if !ok {
		return image.Rectangle{}, false
	}

	rect := first

	for pos := start + 1; pos < end; pos++ {
		if text.Slice(pos, pos+1) == "\n" {
			break
		}

		if r, ok := text.Box(pos); ok {
			rect = rect.Union(r)
		}
	}

	return rect, true
}

// vimCursorPoint is the middle of the character under the cursor.
func (h *handlerState) vimCursorPoint() image.Point {
	p, _ := h.vim.host.Screen().Point(h.vim.host.Cursor())

	return p
}

// followVimCursor moves the real cursor to the vim cursor when following.
func (h *handlerState) followVimCursor() {
	if h.vim.follow {
		h.moveToVimCursor()
	}
}

// moveToVimCursor moves the real cursor to the vim cursor without clicking.
func (h *handlerState) moveToVimCursor() {
	err := h.actionService.MoveCursorToPoint(h.ctx, h.vimCursorPoint())
	if err != nil {
		h.logger.Debug("Failed to move the cursor to the vim cursor", zap.Error(err))
	}
}

// vimFrame describes the session as it stands.
func (h *handlerState) vimFrame() ports.VimFrame {
	session := h.vim
	text := session.host.Screen()
	machine := session.machine
	cursor := session.host.Cursor()

	frame := ports.VimFrame{
		Screen:  h.screenBounds,
		Region:  session.shown,
		Pending: machine.Pending(),
		Current: -1,
	}

	if session.typing {
		frame.Status = ports.VimStatus{
			Mode: "INSERT",
			Kind: ports.VimModeOther,
			Text: "typing into the app, Escape to stop",
		}

		return frame
	}

	if index, ok := text.ContainerAt(cursor); ok && len(text.Containers()) > 1 {
		container := text.Containers()[index]
		frame.Container = container.Bounds

		// The root is the whole screen. No outline.
		if container.Parent > 0 {
			frame.Block = text.Tree()[container.Parent].Bounds
		}
	}

	if r, ok := text.Box(cursor); ok {
		frame.Cursor = r
	}

	if sel, ok := machine.Selection(); ok {
		// A block draws each line's part. Lines ending before it draw nothing.
		segs := lineSegments(text, sel.Start, sel.End)
		if sel.Block {
			segs = slices.DeleteFunc(sel.Lines, func(seg [2]int) bool { return seg[0] >= seg[1] })
		}

		for _, seg := range segs {
			if r, ok := lineRect(text, seg[0], seg[1]); ok {
				frame.Selection = append(frame.Selection, r)
			}
		}
	}

	if jump := session.jump; jump != nil {
		// Labels wait for the accurate read. Until then letters extend the
		// query.
		labeled := !session.reading

		for index, match := range jump.matches {
			if box, ok := lineRect(text, match[0], match[1]); ok {
				frame.Matches = append(frame.Matches, box)
			}

			box, ok := vimJumpLabelBox(text, match)
			if ok && labeled && jump.labels[index] != "" {
				frame.Labels = append(
					frame.Labels,
					ports.VimLabel{Text: jump.labels[index], Bounds: box},
				)
			}
		}
	} else if machine.Substituting() {
		// Preview what the :s being typed would change.
		changes, _ := machine.Preview(0, text.Len())

		for _, change := range changes {
			if r, ok := lineRect(text, change.Start, max(change.End, change.Start+1)); ok {
				frame.Matches = append(frame.Matches, r)
			}
		}
	} else {
		current, _, typing := machine.Incremental()

		for index, match := range machine.Matches(text, 0, text.Len()) {
			if r, ok := lineRect(text, match[0], match[1]); ok {
				frame.Matches = append(frame.Matches, r)
			}

			if (typing && match[0] == current) ||
				(!typing && cursor >= match[0] && cursor < match[1]) {
				frame.Current = index
			}
		}
	}

	if session.reading && session.preparing {
		frame.Notice = vimPreparingNotice
	}

	frame.Selection = append(frame.Selection, session.flash...)
	frame.Status = vimStatus(session, frame.Current, len(frame.Matches))
	frame.Lens = vimLens(text, cursor)

	// The text is from before the scroll, so shift the frame with it until
	// the re-read.
	if session.stale {
		moveVimFrame(&frame, session.staleNear.Sub(h.vimCursorPoint()), session.region)
	}

	return frame
}

// moveVimFrame shifts frame by offset, clipped to region. The cursor clamps to
// the edge, where the re-read will land it.
func moveVimFrame(frame *ports.VimFrame, offset image.Point, region image.Rectangle) {
	moved := func(rect image.Rectangle) image.Rectangle {
		return rect.Add(offset).Intersect(region)
	}

	if !frame.Cursor.Empty() {
		cursor := frame.Cursor.Add(offset)
		shift := image.Point{
			X: min(max(cursor.Min.X, region.Min.X), region.Max.X-cursor.Dx()) - cursor.Min.X,
			Y: min(max(cursor.Min.Y, region.Min.Y), region.Max.Y-cursor.Dy()) - cursor.Min.Y,
		}
		frame.Cursor = cursor.Add(shift)
	}

	frame.Container = moved(frame.Container)

	var selection []image.Rectangle

	for _, rect := range frame.Selection {
		if rect = moved(rect); !rect.Empty() {
			selection = append(selection, rect)
		}
	}

	frame.Selection = selection

	var matches []image.Rectangle

	current := -1

	for index, rect := range frame.Matches {
		if rect = moved(rect); !rect.Empty() {
			if index == frame.Current {
				current = len(matches)
			}

			matches = append(matches, rect)
		}
	}

	frame.Matches, frame.Current = matches, current

	var labels []ports.VimLabel

	for _, label := range frame.Labels {
		if label.Bounds = moved(label.Bounds); !label.Bounds.Empty() {
			labels = append(labels, label)
		}
	}

	frame.Labels = labels
}

// vimPreparingNotice shows while the vision port prepares the accurate read.
// On macOS that is Vision compiling models after an install or update.
const vimPreparingNotice = "Preparing text recognition\n" +
	"Happens once after an install or a macOS update and takes about a minute. " +
	"Moving around works meanwhile."

// lineSegments splits [start, end) at line breaks.
func lineSegments(text *screentext.Text, start, end int) [][2]int {
	var segs [][2]int

	for start < end {
		lineEnd := end
		if i := strings.IndexByte(text.Slice(start, end), '\n'); i >= 0 {
			lineEnd = start + i
		}

		if lineEnd > start {
			segs = append(segs, [2]int{start, lineEnd})
		}

		start = lineEnd + 1
	}

	return segs
}

// vimChangeCount reports how many places the :s would change, and warns past
// vimMaxEdits.
func vimChangeCount(changes int) string {
	if changes > vimMaxEdits {
		return fmt.Sprintf("%d to change, more than %d at once", changes, vimMaxEdits)
	}

	return strconv.Itoa(changes) + " to change"
}

// vimCompletion is Tab cycling ex commands matching typed. at is the current
// match, or len(matches) when typed is back on the line.
type vimCompletion struct {
	typed   string
	matches []string
	at      int
}

// vimCompletionShown is how many matches the status bar lists per page.
const vimCompletionShown = 8

// vimCompletionList lists the page holding the current match, bracketed. A <
// or > marks more matches before or after.
func vimCompletionList(completion *vimCompletion) string {
	start := 0
	if completion.at < len(completion.matches) {
		start = completion.at / vimCompletionShown * vimCompletionShown
	}

	end := min(start+vimCompletionShown, len(completion.matches))
	shown := make([]string, 0, vimCompletionShown)

	if start > 0 {
		shown = append(shown, "<")
	}

	for index := start; index < end; index++ {
		name := completion.matches[index]
		if index == completion.at {
			name = "[" + name + "]"
		}

		shown = append(shown, name)
	}

	if end < len(completion.matches) {
		shown = append(shown, ">")
	}

	return strings.Join(shown, " ")
}

// vimStatus builds the status bar: mode, then the command line, message or
// pending command, and on the right the recording macro, match position, and
// whether a read is running.
func vimStatus(session *vimSession, current, matches int) ports.VimStatus {
	machine := session.machine
	mode, kind := vimModeName(session)
	status := ports.VimStatus{Mode: mode, Kind: kind}

	switch {
	case session.jump != nil:
		status.Text, status.Typed = "s"+session.jump.query, true
	case machine.Mode() == vim.Cmdline:
		line := machine.Line()
		at := min(max(machine.LineCursor(), 0), len(line))
		status.Text, status.Typed = line[:at]+"▏"+line[at:], true

		if session.completion != nil {
			status.Text += vimStatusGap + vimCompletionList(session.completion)
		}
	case machine.Message() != "":
		status.Text = machine.Message()
	case session.notice != "":
		status.Text = session.notice
	case machine.Shown() != "":
		status.Text = machine.Shown()
	}

	var right []string

	if r := machine.Recording(); r != 0 {
		right = append(right, "recording @"+string(r))
	}

	switch {
	case matches > 0 && machine.Substituting():
		right = append(right, vimChangeCount(matches))
	case matches > 0:
		at := "-"
		if current >= 0 {
			at = strconv.Itoa(current + 1)
		}

		right = append(right, "["+at+"/"+strconv.Itoa(matches)+"]")
	}

	if session.reading || session.stale {
		right = append(right, "reading…")
	}

	status.Right = strings.Join(right, vimStatusGap)

	return status
}

// vimStatusGap separates the parts of the status bar's text.
const vimStatusGap = "   "

// vimModeName returns the status chip's mode name and style.
func vimModeName(session *vimSession) (string, ports.VimModeKind) {
	machine := session.machine

	if session.jump != nil {
		return "JUMP", ports.VimModeOther
	}

	if sel, ok := machine.Selection(); ok {
		switch sel.Kind {
		case "V":
			return "V-LINE", ports.VimModeVisual
		case "<C-v>":
			return "V-BLOCK", ports.VimModeVisual
		default:
			return "VISUAL", ports.VimModeVisual
		}
	}

	switch {
	case machine.Mode() == vim.Cmdline:
		return "COMMAND", ports.VimModeOther
	case machine.Pending():
		return "PENDING", ports.VimModeOther
	default:
		return "NORMAL", ports.VimModeNormal
	}
}

// vimLens splits the word under the cursor around the cursor's character.
// Empty on a blank.
func vimLens(text *screentext.Text, cursor int) ports.VimLens {
	all := text.String()
	if cursor < 0 || cursor >= len(all) {
		return ports.VimLens{}
	}

	r, size := utf8.DecodeRuneInString(all[cursor:])
	if unicode.IsSpace(r) {
		return ports.VimLens{}
	}

	start := cursor
	for start > 0 {
		prev, n := utf8.DecodeLastRuneInString(all[:start])
		if unicode.IsSpace(prev) {
			break
		}

		start -= n
	}

	end := cursor + size
	for end < len(all) {
		next, n := utf8.DecodeRuneInString(all[end:])
		if unicode.IsSpace(next) {
			break
		}

		end += n
	}

	return ports.VimLens{
		Before: all[start:cursor],
		At:     all[cursor : cursor+size],
		After:  all[cursor+size : end],
	}
}
