//go:build windows

package windows

import (
	"errors"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// UI change notifications for the focused app via SetWinEventHook, the
// Windows side of hints auto-refresh (darwin uses AXObserver).
//
// Only structural events are hooked, scoped to the processes owning the
// foreground window or its child windows. UWP content runs in a separate
// process under the frame host, so a watch can hook several. Text, name, value
// and location changes aren't hooked, so clocks and progress bars stay quiet.
//
// Browsers rewrite text as a hide plus a static text show. The classifier
// goroutine counts a hide as a change only when no text show balances it. Its
// role lookups are cross-process, so they stay off the pump thread.
const (
	eventSystemMenuStart    = 0x0004
	eventSystemMenuPopupEnd = 0x0007
	eventObjectCreate       = 0x8000
	eventObjectDestroy      = 0x8001
	eventObjectShow         = 0x8002
	eventObjectHide         = 0x8003

	objidWindow = 0
	objidCaret  = -8
	objidCursor = -9

	// roleSystemStaticText is ROLE_SYSTEM_STATICTEXT, the role of a text node.
	roleSystemStaticText = 0x29

	// wmUIWatchRetarget (WM_APP + 0x21) asks the pump thread to hook
	// (wParam 1) or unhook (wParam 0). A hook targets the foreground app, or
	// the process in lParam when nonzero.
	wmUIWatchRetarget = 0x8021

	// uiWatchMaxProcesses bounds how many processes one watch hooks.
	uiWatchMaxProcesses = 4

	// uiEventQueueSize sizes the pump to classifier queue. When full, the
	// event is dropped and counted as a change.
	uiEventQueueSize = 256

	// uiChangeQuiet is how long the classifier ignores events after it
	// reports a change.
	uiChangeQuiet = 150 * time.Millisecond

	// uiHideBalanceWindow is how long a hide waits for the text show that
	// would balance it.
	uiHideBalanceWindow = 50 * time.Millisecond

	// uiClassifyJoinLimit is how long Stop waits for a role lookup to return.
	uiClassifyJoinLimit = time.Second

	coinitMultithreaded = 0x0
)

var (
	procAccessibleObjectFromEvent = windows.NewLazySystemDLL("oleacc.dll").
					NewProc("AccessibleObjectFromEvent")
	procVariantClear = windows.NewLazySystemDLL("oleaut32.dll").NewProc("VariantClear")
	procCoInitialize = windows.NewLazySystemDLL("ole32.dll").NewProc("CoInitializeEx")
	procCoUninit     = windows.NewLazySystemDLL("ole32.dll").NewProc("CoUninitialize")
	procEnumChildWin = user32.NewProc("EnumChildWindows")

	// activeUIChangeWatcher receives events from uiChangeEventProc. Atomic
	// like activeForegroundWatcher.
	activeUIChangeWatcher atomic.Pointer[UIChangeWatcher]

	// The callbacks are allocated once for the process, never per watcher,
	// because a syscall.NewCallback slot is never freed.
	uiChangeEventProcPtr = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(uiChangeEventProc)
	})
	enumChildProcPtr = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(enumChildProc)
	})

	// enumChildPIDs collects the child windows' processes during one
	// EnumChildWindows call. Only the pump thread touches it.
	enumChildPIDs []uint32
)

var errUIChangeWatcherCallbackNil = errors.New("UI change watcher callback is nil")

type uiEvent struct {
	event  uint32
	hwnd   uintptr
	object int32
	child  int32
}

// UIChangeWatcher reports structural changes in the focused application's
// interface to a callback.
type UIChangeWatcher struct {
	onChange func()
	ownPID   uint32
	threadID uint32
	events   chan uiEvent
	overflow atomic.Bool
	// watching is cleared by Unwatch so the classifier drops queued events
	// without looking up their roles.
	watching atomic.Bool
	// session counts Watch calls so the classifier resets its state per watch.
	session atomic.Uint64

	stopOnce     sync.Once
	pumpDone     chan struct{}
	classifyStop chan struct{}
	classifyDone chan struct{}
	started      chan struct{}

	// hooks and hookedPIDs belong to the pump thread.
	hooks      []uintptr
	hookedPIDs []uint32
}

// StartUIChangeWatcher starts the pump thread and classifier with nothing
// hooked, and returns once the pump takes messages. callback runs on the
// classifier goroutine and must not block.
func StartUIChangeWatcher(onChange func()) (*UIChangeWatcher, error) {
	if onChange == nil {
		return nil, errUIChangeWatcherCallbackNil
	}

	watcher := &UIChangeWatcher{
		onChange:     onChange,
		ownPID:       windows.GetCurrentProcessId(),
		events:       make(chan uiEvent, uiEventQueueSize),
		pumpDone:     make(chan struct{}),
		classifyStop: make(chan struct{}),
		classifyDone: make(chan struct{}),
		started:      make(chan struct{}),
	}

	go watcher.run()

	<-watcher.started

	go watcher.classify()

	return watcher, nil
}

// Watch hooks the foreground app, replacing earlier hooks, unless the
// foreground window is Neru's. It returns at once, so a caller may hold a lock.
func (w *UIChangeWatcher) Watch() {
	w.session.Add(1)
	w.watching.Store(true)
	w.post(1, 0)
}

// Unwatch unhooks everything. It returns at once, so an event in flight can
// still be reported after.
func (w *UIChangeWatcher) Unwatch() {
	w.watching.Store(false)
	w.post(0, 0)
}

// Stop unhooks, ends the pump thread and classifier, and waits for both. It
// waits at most uiClassifyJoinLimit for a hung role lookup. Don't call it
// under a lock the callback or a key handler takes.
func (w *UIChangeWatcher) Stop() {
	w.stopOnce.Do(func() {
		discardCall(procPostThreadMessageW.Call(uintptr(w.threadID), wmQuit, 0, 0))
		<-w.pumpDone
		close(w.classifyStop)

		select {
		case <-w.classifyDone:
		case <-time.After(uiClassifyJoinLimit):
		}
	})
}

func (w *UIChangeWatcher) post(watch uintptr, pid uint32) {
	discardCall(procPostThreadMessageW.Call(
		uintptr(w.threadID),
		wmUIWatchRetarget,
		watch,
		uintptr(pid),
	))
}

// uiChangeEventProc is the WINEVENTPROC called on the pump thread. It drops
// caret and cursor events and hands the rest to the classifier without
// blocking.
func uiChangeEventProc(
	_ uintptr,
	event uint32,
	hwnd uintptr,
	object int32,
	child int32,
	_ uint32,
	_ uint32,
) uintptr {
	if object == objidCaret || object == objidCursor {
		return 0
	}

	current := activeUIChangeWatcher.Load()
	if current == nil {
		return 0
	}

	select {
	case current.events <- uiEvent{event: event, hwnd: hwnd, object: object, child: child}:
	default:
		current.overflow.Store(true)
	}

	return 0
}

func (w *UIChangeWatcher) run() {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()
	defer close(w.pumpDone)

	// Watch posts to this thread as soon as Start returns, so the queue is
	// created before the thread ID is published (see StartKeyboardHook).
	var message msg

	discardCall(procPeekMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0, pmNoRemove))

	threadID, _, _ := procGetCurrentThreadID.Call()
	w.threadID = uint32(threadID)
	activeUIChangeWatcher.Store(w)

	close(w.started)

	defer func() {
		w.unhookAll()
		activeUIChangeWatcher.CompareAndSwap(w, nil)
	}()

	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if ret == 0 || int32(ret) == -1 {
			return
		}

		if message.hwnd == 0 && message.message == wmUIWatchRetarget {
			w.retarget(message.wParam != 0, uint32(message.lParam))

			continue
		}

		discardCall(procTranslateMessage.Call(uintptr(unsafe.Pointer(&message))))
		discardCall(procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message))))
	}
}

// retarget runs on the pump thread. It drops old hooks, then for a watch hooks
// the foreground window's processes, or pid when nonzero.
func (w *UIChangeWatcher) retarget(watch bool, pid uint32) {
	if !watch {
		w.unhookAll()

		return
	}

	pids := []uint32{pid}

	if pid == 0 {
		foreground := uintptr(windows.GetForegroundWindow())
		if foreground == 0 {
			return
		}

		pids = windowProcesses(foreground)
		if len(pids) == 0 || pids[0] == w.ownPID {
			return
		}
	}

	if slices.Equal(pids, w.hookedPIDs) {
		return
	}

	w.unhookAll()

	spans := [][2]uintptr{
		{eventSystemMenuStart, eventSystemMenuPopupEnd},
		{eventObjectCreate, eventObjectHide},
	}

	for _, target := range pids {
		for _, span := range spans {
			hook, _, _ := procSetWinEventHook.Call(
				span[0],
				span[1],
				0,
				uiChangeEventProcPtr(),
				uintptr(target),
				0,
				wineventOutOfContext,
			)
			if hook != 0 {
				w.hooks = append(w.hooks, hook)
			}
		}
	}

	// A target not hooked in full is hooked again on the next watch.
	if len(w.hooks) == len(pids)*len(spans) {
		w.hookedPIDs = pids
	}
}

func (w *UIChangeWatcher) unhookAll() {
	for _, hook := range w.hooks {
		discardCall(procUnhookWinEvent.Call(hook))
	}

	w.hooks, w.hookedPIDs = nil, nil
}

// windowProcesses returns the process of hwnd first, then the other
// processes owning its child windows, at most uiWatchMaxProcesses in all.
func windowProcesses(hwnd uintptr) []uint32 {
	var pid uint32

	_, _ = windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	if pid == 0 {
		return nil
	}

	enumChildPIDs = append(enumChildPIDs[:0], pid)

	discardCall(procEnumChildWin.Call(hwnd, enumChildProcPtr(), 0))

	return slices.Clone(enumChildPIDs)
}

func enumChildProc(hwnd uintptr, _ uintptr) uintptr {
	var pid uint32

	_, _ = windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	if pid != 0 && !slices.Contains(enumChildPIDs, pid) {
		enumChildPIDs = append(enumChildPIDs, pid)
	}

	if len(enumChildPIDs) >= uiWatchMaxProcesses {
		return 0
	}

	return 1
}

// classify turns hooked events into change reports. It initializes COM on its
// locked thread for the role lookups.
func (w *UIChangeWatcher) classify() {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()
	defer close(w.classifyDone)

	hr, _, _ := procCoInitialize.Call(0, coinitMultithreaded)
	if int32(hr) >= 0 {
		defer func() { discardCall(procCoUninit.Call()) }()
	}

	classifier := uiChangeClassifier{role: accessibleRole}

	balance := time.NewTimer(time.Hour)
	balance.Stop()

	report := func() {
		classifier.reported(time.Now())
		balance.Stop()
		w.onChange()
	}

	// watched reports whether events still count. On a new watch it resets
	// the classifier.
	session := w.session.Load()
	watched := func() bool {
		if !w.watching.Load() {
			return false
		}

		if current := w.session.Load(); current != session {
			session = current
			classifier = uiChangeClassifier{role: accessibleRole}

			balance.Stop()
		}

		return true
	}

	for {
		select {
		case <-w.classifyStop:
			return
		case <-balance.C:
			if watched() && classifier.balanceDue() {
				report()
			}
		case event := <-w.events:
			if !watched() {
				continue
			}

			if w.overflow.Swap(false) {
				report()

				continue
			}

			switch classifier.observe(event, time.Now()) {
			case uiVerdictChange:
				report()
			case uiVerdictAwaitBalance:
				balance.Reset(uiHideBalanceWindow)
			case uiVerdictNone:
			}
		}
	}
}

type uiVerdict int

const (
	uiVerdictNone uiVerdict = iota
	uiVerdictChange
	uiVerdictAwaitBalance
)

// uiChangeClassifier decides which events are a change:
//   - a menu or window appearing or vanishing
//   - a shown object that isn't a text node
//   - a burst of hides that outnumber the text shows within
//     uiHideBalanceWindow (plus one just before)
//
// An object both hidden and destroyed counts once. After a change it ignores
// events for uiChangeQuiet.
type uiChangeClassifier struct {
	role         func(uiEvent) int32
	quietUntil   time.Time
	hidden       map[uiEvent]struct{}
	textShows    int
	lastTextShow time.Time
}

// observe sorts one event. uiVerdictAwaitBalance asks for balanceDue to run
// uiHideBalanceWindow from now.
func (c *uiChangeClassifier) observe(event uiEvent, now time.Time) uiVerdict {
	if now.Before(c.quietUntil) {
		return uiVerdictNone
	}

	switch {
	case event.event >= eventSystemMenuStart && event.event <= eventSystemMenuPopupEnd,
		event.object == objidWindow:
		return uiVerdictChange
	case event.event == eventObjectHide || event.event == eventObjectDestroy:
		return c.hide(event, now)
	case c.role(event) == roleSystemStaticText:
		c.lastTextShow = now
		if len(c.hidden) > 0 {
			c.textShows++
		}

		return uiVerdictNone
	default:
		return uiVerdictChange
	}
}

// hide records one object hidden or destroyed. The first hide opens a burst,
// and a text show just before it already balances one hide.
func (c *uiChangeClassifier) hide(event uiEvent, now time.Time) uiVerdict {
	event.event = 0

	if len(c.hidden) == 0 {
		c.hidden = map[uiEvent]struct{}{event: {}}
		c.textShows = 0

		if now.Sub(c.lastTextShow) <= uiHideBalanceWindow {
			c.textShows = 1
		}

		return uiVerdictAwaitBalance
	}

	c.hidden[event] = struct{}{}

	return uiVerdictNone
}

// balanceDue closes the burst of hides and reports whether it removed
// something. A text show counted in this burst cannot balance the next one.
func (c *uiChangeClassifier) balanceDue() bool {
	removed := len(c.hidden) > c.textShows
	c.hidden, c.textShows, c.lastTextShow = nil, 0, time.Time{}

	return removed
}

// reported starts the quiet period after a change.
func (c *uiChangeClassifier) reported(now time.Time) {
	c.quietUntil = now.Add(uiChangeQuiet)
	c.hidden, c.textShows, c.lastTextShow = nil, 0, time.Time{}
}

// variant is the VARIANT layout. Its union holds two pointers, so it is 24
// bytes on 64-bit Windows and 16 on 32-bit.
type variant struct {
	vt    uint16
	_     [6]byte
	value [2]uintptr
}

const (
	vtI4                  = 3
	iaccessibleGetAccRole = 13
	iunknownRelease       = 2
)

// comCall invokes vtable slot index on this and returns the HRESULT. The
// uintptrescapes directive keeps out params in args on the heap, so a stack
// move can't leave COM writing into the old frame.
//
//go:uintptrescapes
func comCall(this unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(this)
	method := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))

	full := make([]uintptr, 0, len(args)+1)
	full = append(full, uintptr(this))
	full = append(full, args...)

	ret, _, _ := syscall.SyscallN(method, full...)

	return ret
}

// accessibleRole returns the MSAA role of the event's object, or -1 if
// unreadable. get_accRole takes the VARIANT by value, which amd64 and arm64
// pass by address. 32-bit Windows passes it on the stack, which isn't
// supported, so every shown object counts as a change there.
func accessibleRole(event uiEvent) int32 {
	if unsafe.Sizeof(uintptr(0)) != unsafe.Sizeof(uint64(0)) {
		return -1
	}

	var acc unsafe.Pointer

	child, role := new(variant), new(variant)

	result, _, _ := procAccessibleObjectFromEvent.Call(
		event.hwnd,
		uintptr(uint32(event.object)),
		uintptr(uint32(event.child)),
		uintptr(unsafe.Pointer(&acc)),
		uintptr(unsafe.Pointer(child)),
	)
	if int32(result) < 0 || acc == nil {
		return -1
	}

	defer func() {
		comCall(acc, iunknownRelease)

		discardCall(procVariantClear.Call(uintptr(unsafe.Pointer(child))))
		discardCall(procVariantClear.Call(uintptr(unsafe.Pointer(role))))
	}()

	childCopy := *child

	result = comCall(
		acc,
		iaccessibleGetAccRole,
		uintptr(unsafe.Pointer(&childCopy)),
		uintptr(unsafe.Pointer(role)),
	)
	if int32(result) < 0 || role.vt != vtI4 {
		return -1
	}

	return int32(role.value[0])
}
