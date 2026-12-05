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

// UI-change notifications for the focused application via SetWinEventHook,
// the Windows counterpart of the darwin AXObserver behind hints auto-refresh.
//
// The watcher hooks only structural events, scoped to the processes that own
// the foreground window or one of its child windows. A UWP app draws its
// content in a process of its own under the frame host's window, which is why
// a watch can hook more than one process. Text, name, value and location
// changes are outside the hooked ranges, so a ticking clock or a progress bar
// reports nothing.
//
// Browsers report a changed text node as the old node hidden and a new static
// text node shown. A classifier goroutine looks up the role of each shown
// object and counts a hide as a change only when no text show balances it, so
// rewritten text is ignored while added and removed elements are not. The
// lookup is a cross-process accessibility call, so it runs on the classifier
// goroutine and never on the hook's pump thread. After the classifier reports
// a change it skips events for uiChangeQuiet, because the consumer collapses a
// burst into one scan.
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

	// wmUIWatchRetarget asks the pump thread to hook (wParam 1) or to unhook
	// (wParam 0). A hook targets the foreground application, or the process
	// lParam names when it is not 0. It is WM_APP + 0x21.
	wmUIWatchRetarget = 0x8021

	// uiWatchMaxProcesses bounds how many processes one watch hooks.
	uiWatchMaxProcesses = 4

	// uiEventQueueSize sizes the queue from the pump thread to the classifier.
	// A full queue drops the event and reports a change, since a flood that
	// size is one.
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

	// activeUIChangeWatcher is the watcher uiChangeEventProc offers events
	// to. It is atomic for the reason activeForegroundWatcher is.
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
	// watching is cleared by Unwatch, so the classifier drops the events
	// still queued rather than looking up their roles in the app.
	watching atomic.Bool
	// session counts the calls to Watch, so the classifier starts each watch
	// without the last one's quiet period or open burst of hides.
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

// StartUIChangeWatcher starts the pump thread and the classifier, with
// nothing hooked yet, and returns once the pump thread takes messages. Its
// callback runs on the classifier goroutine, never inside a Win32 callback,
// and must not block.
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

// Watch hooks the application in the foreground, replacing what was hooked
// before, unless the foreground window is Neru's own. It returns at once and
// the pump thread does the work, so a caller may hold a lock.
func (w *UIChangeWatcher) Watch() {
	w.session.Add(1)
	w.watching.Store(true)
	w.post(1, 0)
}

// Unwatch unhooks everything. It returns at once, like Watch, so an event
// already on its way can still be reported after it returns.
func (w *UIChangeWatcher) Unwatch() {
	w.watching.Store(false)
	w.post(0, 0)
}

// Stop unhooks, ends the pump thread and the classifier, and waits for both.
// The classifier may be inside a cross-process accessibility call to an app
// that has stopped answering, so Stop waits for it at most uiClassifyJoinLimit
// and must not run under a lock that the callback or a key handler takes.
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

// uiChangeEventProc is the WINEVENTPROC Windows calls on the pump thread. It
// drops the caret and the cursor, which move with every keystroke and pointer
// motion, and offers the rest to the classifier without blocking.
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

// retarget runs on the pump thread. A watch hooks the processes behind the
// foreground window, or pid when it is not 0, and an unhook or a watch of a
// new target first drops the old hooks.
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

// classify turns hooked events into change reports. It owns a COM apartment
// for the role lookups.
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

// uiChangeClassifier decides which events are a change. A menu or a window
// appearing or vanishing is one outright. An object shown is one unless it is
// a text node. An object hidden is gone by now and cannot be looked up. The
// classifier counts the objects hidden in a burst against the text shows that
// arrive within uiHideBalanceWindow of the first hide, plus one shown just
// before it, because a rewritten text node arrives as one hide and one show.
// The burst is a change only when the hides outnumber the shows. An object
// both hidden and destroyed counts once. After a reported change it ignores events for
// uiChangeQuiet.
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

// balanceDue settles the burst of hides and reports whether it removed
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

// comCall invokes the COM method at vtable slot index on this and returns its
// HRESULT.
//
// The out-parameter addresses in args are uintptrs, which the runtime does
// not track. If the stack grows before SyscallN runs, the caller's variables
// move and COM writes into the old frame. //go:uintptrescapes moves them to
// the heap and keeps them alive for the call, as it does for syscall.Proc.Call.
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

// accessibleRole returns the MSAA role of the event's object, or -1 when the
// object cannot be read. get_accRole takes the child VARIANT by value, which
// amd64 and arm64 pass as the address of a copy the callee may write to,
// because it is wider than 16 bytes there. 32-bit Windows passes its four
// words on the stack, which this code does not build, so there every shown
// object counts as a change.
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
