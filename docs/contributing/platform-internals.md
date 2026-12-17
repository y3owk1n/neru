# Platform internals

How each capability is implemented on each platform and backend. This page
covers mechanism. Status, labels and gaps are in
[platform support](../reference/platform-support.md), and where platform code
goes is in the [porting guide](porting.md).

## Linux backend detection

Neru picks one backend at startup from `XDG_CURRENT_DESKTOP`,
`WAYLAND_DISPLAY` and `DISPLAY`. `neru doctor` reports it as `display_server`.

| Backend           | Detected when                                                                                  |
| ----------------- | ---------------------------------------------------------------------------------------------- |
| `x11`             | `DISPLAY` set, no `WAYLAND_DISPLAY`                                                            |
| `wayland-wlroots` | Sway, Hyprland, niri, River, Wayfire, labwc, a `:wlroots` tag, or unset `XDG_CURRENT_DESKTOP` |
| `wayland-kde`     | `XDG_CURRENT_DESKTOP` contains `KDE`                                                           |
| `wayland-cosmic`  | `XDG_CURRENT_DESKTOP` contains `COSMIC`                                                        |
| `wayland-gnome`   | `XDG_CURRENT_DESKTOP` contains `GNOME`                                                         |
| `wayland-other`   | Any other Wayland compositor                                                                   |
| `unknown`         | Neither `WAYLAND_DISPLAY` nor `DISPLAY`                                                        |

Which backends are supported is in
[Linux setup](../guide/linux.md#supported-desktops). On GNOME the overlay is
X11 and Cairo on Xwayland, the cursor position comes from an Xwayland window,
keyboard capture is the evdev proxy alone, and the focused app and window
origin come from the Neru GNOME Shell extension. Otherwise GNOME matches the
KDE column below.

## Implementation matrix

The API or protocol behind each capability. KDE and wlroots are both Wayland
with `wlr-layer-shell` overlays. Whether each capability works is in the user
[capability matrix](../reference/platform-support.md#capability-matrix), and
the footnotes below give the mechanism behind its limits.

| Capability                    | macOS                    | Linux X11              | Linux Wayland (wlroots)      | Linux Wayland (KDE)     | Windows                      |
| ----------------------------- | ------------------------ | ---------------------- | ---------------------------- | ----------------------- | ---------------------------- |
| **Screen bounds / enumeration** | Cocoa               | XRandR              | xdg-output                | xdg-output           | `EnumDisplayMonitors`     |
| **Display hotplug events**    | screen-params notif.  | RandR event fd      | `wl_output` events        | `wl_output` events   | `WM_DISPLAYCHANGE`        |
| **Focused app identity**      | NSWorkspace + AX      | `_NET_ACTIVE_WINDOW` / `WM_CLASS` | app_id only (see below) | app_id only     | `GetForegroundWindow`     |
| **App watcher (focus change)**| NSWorkspace observer  | event-driven        | event-driven              | event-driven         | `SetWinEventHook`         |
| **Keymap learns the focused app** | published by the watcher | published by the watcher | published by the watcher | published by the watcher | published by the watcher |
| **Cursor position**           | `CGEventGetLocation`  | `XQueryPointer`     | `hyprctl` on Hyprland, else sync-surface cache | sync-surface cache | `GetCursorPos` |
| **Cursor move**               | `CGEventPost` | XTest (`XTestFakeMotionEvent`) | `zwlr_virtual_pointer` | libei                | `SetCursorPos`, glided while a button is held |
| **Mouse buttons / drag**      | `CGEventPost`         | XTest ⁶             | `zwlr_virtual_pointer` ⁶  | libei ⁶              | `SendInput` ⁶             |
| **Scroll injection**          | both axes             | both axes ⁶         | both axes, virtual pointer (uinput on Hyprland ⁸) | both axes, libei scroll delta | both axes ⁶               |
| **Modified scroll (`--modifier`)** | `CGEventSetFlags` on every chunk | XTest key hold ⁶ | virtual keyboard + virtual pointer (uinput on Hyprland ⁸) | libei | `SendInput` key hold ⁶ |
| **Smooth cursor animation**   | incl. relative, opt-in | incl. relative, opt-in | incl. relative, opt-in | incl. relative, opt-in | incl. relative, opt-in |
| **Held-key glide (`held_repeat`)** | `CGEventPost` per tick | XTest per tick | virtual-pointer relative motion per tick | libei per tick | `SetCursorPos` per tick, one relative drag step while a button is held |
| **Smooth scroll animation**   | continuous axis       | whole notches only ³ | continuous axis ³ (whole notches when modified on Hyprland ⁸) | libei scroll delta ³ | 120ths of a notch ³ |
| **Element discovery (hints)** | AXUIElement           | AT-SPI walk         | AT-SPI walk               | AT-SPI walk          | UIA, control view only    |
| **Overlay**                   | NSPanel + CoreAnimation | X11 + Cairo       | layer-shell + Cairo       | layer-shell + Cairo  | DirectComposition + Direct2D (GDI fallback, and windows/arm64 is GDI only ⁹) |
| **Global hotkeys**            | one shared CGEventTap | `XGrabKey`          | evdev proxy (`input` group) | evdev proxy (`input` group) | `RegisterHotKey`          |
| **Keyboard capture**          | CGEventTap            | `XGrabKeyboard`     | evdev proxy (uinput, wl-keyboard fallback) | evdev proxy (uinput) | `WH_KEYBOARD_LL`          |
| **Modifier passthrough**      | CGEventTap forwards or blocks per event | none, the grab is all-or-nothing | evdev backend only        | evdev backend only   | `WH_KEYBOARD_LL` forwards or blocks per event |
| **Dark mode detection**       | Cocoa appearance      | xdg appearance portal | xdg appearance portal   | kdeglobals + portal  | registry                  |
| **Font resolution**           | NSFont                | fontconfig          | fontconfig                | fontconfig           | GDI `EnumFontFamiliesExW` ¹ |
| **Text measurement**          | CoreText              | Cairo text extents ¹ | Cairo text extents ¹      | Cairo text extents ¹ | GDI `GetTextExtentPoint32W` ¹ |
| **System tray**               | NSStatusItem ⁷        | D-Bus StatusNotifierItem ⁷ | StatusNotifierItem ⁷      | StatusNotifierItem ⁷ | Win32 notification area ⁷ |
| **Clipboard (`copy_text`)**   | `pbcopy`, `LANG` forced to UTF-8 | `xclip`, else `xsel` | `wl-copy`, else `xclip`/`xsel` on Xwayland | `wl-copy`, else `xclip`/`xsel` on Xwayland | `SetClipboardData` (Unicode) |
| **Native alerts**             | NSAlert               | D-Bus, not modal    | D-Bus, not modal          | D-Bus, not modal     | `MessageBoxW`             |
| **Native notifications**      | UNNotification        | `org.freedesktop.Notifications` | `org.freedesktop.Notifications` | `org.freedesktop.Notifications` | Tray balloon tips ⁷ |
| **Secure input detection**    | private macOS API     | always false        | always false              | always false         | always false              |
| **System cursor hide**        | `CGDisplayHideCursor` | none                | none                      | none                 | none                      |
| **`monitor_select` mode**     | native panels         | Cairo panels        | Cairo panels              | Cairo panels         | layered panels            |
| **`vim` mode**                | CALayers on the shared window | Cairo on the shared overlay | Cairo on the shared overlay | Cairo on the shared overlay | the shared overlay window |
| **Screen capture**            | ScreenCaptureKit      | `XGetImage`         | `wlr-screencopy`          | portal ScreenCast, consent ⁴ | `BitBlt` ⁴        |
| **Vision / OCR detection**    | Vision framework      | tesseract and contour ⁵ | tesseract and contour ⁵ | tesseract and contour ⁵ | `Windows.Media.Ocr` and contour ⁵ |
| **Key feed (`action feed`)** | `CGEventPost`         | XTest                | uinput / virtual-keyboard | uinput               | `SendInput`               |
| **Service management (`neru services`)** | launchd user agent | systemd user unit only ² | systemd user unit only ² | systemd user unit only ² | Task Scheduler logon task |

Each footnote gives the mechanism. The effect a user sees is in the
[user notes](../reference/platform-support.md#notes) and the [font rules](../reference/configuration.md#fonts).

¹ **Font resolution.** Linux and Windows resolve a family at load and fall back
when it is missing. Some text has no glyphs in the family, such as Chinese in a
Latin font. Linux draws and measures that text in the first font fontconfig
finds that has them, because Cairo's text API does not fall back by itself.
macOS and the non-CGO Linux build let the renderer substitute at draw time.
**Text measurement** sizes boxes from the text. The non-CGO Linux build has no
Cairo, so it estimates.

² **Service management** writes a systemd user unit tied to
`graphical-session.target`, so logging out and in restarts the daemon. Other
init systems get `ERR_NOT_SUPPORTED`
([Linux setup](../guide/linux.md#systemd-user-service)).

³ **Smooth scroll granularity.** Every backend sends the same total distance.
wlroots and libei send fractional deltas, Windows sends 120ths of a notch, and
X11 sends whole notches. Linux notch paths use 30 px per notch, rounded, at
least one. On wlroots and libei an unanimated scroll sends the same deltas,
in 30 px events (Firefox moves at most a page per event). When a scroll would
take more than 1000 events, or 50 in one animation frame, each event carries
more. libei sends a scroll of more than 50 events 50 at a time, 9 ms apart.
After a longer burst KDE delivered the next scrolls late or not at all.
Scrolls sent meanwhile wait and run in order. One going the same way as the
scroll waiting before it joins that one.

⁴ **Screen capture.** X11, wlroots and Windows capture without a prompt. KWin
supports neither protocol, so KDE uses the `org.freedesktop.portal.ScreenCast`
portal over PipeWire. The grant is kept under `$XDG_STATE_HOME/neru/`. A
region that leaves the screen, spans two Wayland outputs, or lies on an
unshared monitor fails rather than coming back clipped. Scaled outputs return
physical pixels.

On macOS, Neru caches ScreenCaptureKit's list of displays. It drops the cache
when the display configuration changes or a capture fails. `contour` and
`segment` capture only their region, through a source rect, at its size in
points. They fall back to the whole display holding it. `vision` captures the
whole display at its size in points. Neru does not use macOS 15.2's
`captureImageInRect:`, because it leaks the captured image on every call.

On Windows the `contour` and `segment` strategies get the monitor's DPI scale.
Their size rules are in points and their results stay in physical pixels.
The rectangle half of `vision` still applies them in physical pixels.

How each platform handles Neru's own windows in a capture:

- macOS leaves them out with the ScreenCaptureKit content filter.
- From Windows 10 version 2004, each capture sets
  `SetWindowDisplayAffinity(WDA_EXCLUDEFROMCAPTURE)` on every window Neru shows.
  It waits one `DwmFlush` for the compositor to apply it, reads the screen with
  `BitBlt` and restores `WDA_NONE`. Between captures the windows show up in a
  screen share or recording. When the overlay is hidden from screen shares,
  every window keeps `WDA_EXCLUDEFROMCAPTURE`. A window opened later gets it
  when it registers, and a capture skips the restore.
- On Linux the overlay hides itself around each capture, through a hider it
  registers with `platform/linux` (`capture_exclusion.go`). Under its render
  lock it clears what it shows without unmapping, so the overlay keeps the
  keyboard. Wayland commits a cleared spare buffer and waits for the
  compositor's frame callback. X11 copies the window into a server-side
  pixmap, clears it, syncs, and waits 120 ms when a compositing manager owns
  `_NET_WM_CM_S<n>`. After the capture the drawn buffer or the copy is put
  back unchanged.

  The mode and sticky-modifier badges are separate surfaces. On Wayland each is
  a sub-surface of the overlay, and on X11 a window beside it. The hider hides
  each one inside the captured rectangle along with the overlay and restores it
  after. The click indicator is also a separate surface and stays in the
  capture.
- Windows builds older than 2004 capture Neru's windows with the rest of the
  screen. There a hints refresh with a screen-reading strategy removes the old
  labels before it captures, and snap refuses those strategies while a mode is
  open.

⁵ **Vision.** Linux uses tesseract. The binary does not link it. `ocr.c`
loads `libtesseract.so.5`, or a full version name such as Fedora's
`libtesseract.so.5.5`, the first time text recognition runs, and tries again
on a later call after a failure. A missing library gets `ERR_NOT_SUPPORTED`
naming the package. It finds language data through `TESSDATA_PREFIX` and then
the distribution paths. A missing `eng.traineddata` gets `ERR_NOT_SUPPORTED`
naming that file.

On Linux, a vim accurate read reads the frame a second time in the languages of other
scripts the locale names, such as Chinese or Russian. With none named, vim
keeps the fast read and reads nothing a second time. The second read runs on a
separately locked engine, so the fast read a keystroke waits on does not
queue behind it.

The second read's line replaces eng's where it has a wide character or mostly
non-Latin letters and eng's has neither. A few Cyrillic lookalikes that a
Russian read puts in an English line do not count.

tesseract's boxes for
Chinese and Japanese characters drift by most of a character. So a run of them
becomes one word, cut into cells of even pitch at blank columns where possible.
The second read scales the frame to two pixels a point, because at one
tesseract keeps eng's reading of small Chinese.

Windows uses `Windows.Media.Ocr`, which reports no per-word confidence. Its
engine reads in the first account language with an OCR pack. A vim accurate
read also reads the frame with an engine for the first Chinese, Japanese or
Korean language in `GlobalizationPreferences.Languages`, built with
`TryCreateFromLanguage`. It merges the lines as Linux does. With no such
language, or when the first engine already reads it, vim keeps the fast read.
Its character boxes are exact, so a wide run's cells come from them, not
from an even pitch.

Each engine runs on its own worker thread, and the accurate read has its own
copy of the first engine. A fast read does not queue behind it.

On Linux and Windows, the contour detector finds rectangles in the same frame,
with its shipped thresholds.

macOS places hints with Vision's fast recognizer over the whole frame. At that
size it misreads small text. It reads only Latin script, so Chinese, Japanese
or Korean comes out as Latin noise.

On macOS, `copy_text` reads a screen-found hint again on a capture of only
the hint's box. Once vim mode's accurate read is prepared, `copy_text` reads that capture
with the accurate recognizer, in the helper process vim mode uses. The accurate
recognizer reads all scripts and spells small text correctly.

`copy_text` uses the fast recognizer in three cases: until the preparation is
done, when the helper fails, and when the accurate read finds no text. It runs
with language correction off, at three times the box's size in points.

Any one fast read of that capture can still swap a letter. So Neru reads a
one-line box at five heights from 80 to 120 pixels and keeps the most common
result. That reads every line of the OCR fixtures word for word. One read at
the captured size misread about one line in seven.

A read that takes longer than 500 ms is dropped, and the copy uses the hints
pass's text.

Recognized text is not logged or stored.

⁶ **Modifiers on injected input.** On X11, Wayland and Windows, an injected
pointer event gets whatever modifiers the keyboard holds. A chord still held
when you pick a hint would make a ctrl+click. Neru releases those modifiers,
presses the requested ones, and restores both afterwards. This holds across an
animated scroll and until a drag's release. On Wayland the evdev proxy does
this. Without a forwarding proxy (no `/dev/uinput`, or the wl-keyboard
fallback) the click stays modified. On Windows a modifier you let go of during
a drag stays up when the drag ends.

⁷ **Tray and notifications.** Linux tray menus have no item tooltips, because
`com.canonical.dbusmenu` defines none. Windows notifications are balloon tips
on the tray icon, so with no tray they report `ERR_NOT_SUPPORTED`. Windows
alerts are `MessageBoxW` and need no tray.

⁸ **Hyprland scroll** uses the uinput wheel. Chromium and Electron there
ignore a virtual-pointer scroll, and Hyprland drops one while a modifier is
held. Other compositors do not use the uinput wheel for scroll. The compositor
would apply the user's mouse settings to it, and natural scrolling would
reverse it.

⁹ **windows/arm64 overlay** is GDI only, because the Direct2D binding is
amd64-only.

### Notes on the limited entries

**Focused app on Wayland.** wlroots and KWin identify the focused window by
app_id, and per-app config keys on it. They expose no process ID, so anything
that needs one is matched best-effort from the app_id.

**App watcher.** All platforms report activation and deactivation. While
hints auto-refresh watches, they also report front-app switches and the
focused app's UI changes. Launch, terminate, Mission Control and menu tracking
events are macOS-only. On Windows and Linux a menu of the watched app arrives
as a UI change. Neru watches the focused app only while hints are open with
`hints.auto_refresh.enabled` on. It installs nothing before that.

- On macOS an accessibility observer reports the focused app's UI changes. The
  front-app switch and menu tracking sources fire system-wide, so Neru
  installs them only for that time as well.
- On Windows a dedicated thread hooks the process that owns the foreground
  window. It listens for menu events and for objects created, destroyed, shown
  or hidden. It also hooks the processes that own the window's child windows,
  because a UWP app draws its content in a separate process. Text, name, value
  and location changes are outside the hooked ranges.

  Browsers report
  rewritten text as the old text node hidden and a new one shown. So a
  goroutine looks up the MSAA role of each shown object
  (`AccessibleObjectFromEvent`, `IAccessible::get_accRole`). A shown text node
  is not a change. A hidden object counts only when no text node shows within
  50 ms to balance it.
- On Linux the AT-SPI client opens a second connection to the accessibility
  bus, so the events do not reach its `window:activate` listener. It watches
  the bus name of the window the last hints scan read, and any other bus name
  that scan found elements on. It takes these events, matched by sender:
  children added or removed, elements shown or hidden, window creation,
  destruction and activation, and documents loaded or reloaded. Deactivation
  is left out, because Neru's keyboard grab on X11 deactivates the watched
  window as hints open.

  at-spi2-core 2.46 and later accept a registration scoped to those bus names.
  An older registry accepts only a registration for all apps. It returns
  success for the scoped call and ignores it. So Neru reads the registry's
  introspection to tell the two apart.

  Firefox reports rewritten text as a child changed at index -1, which is
  ignored. Chromium reports it as a child removed and a child of role static
  added at the same index. So a goroutine reads the role of each added child
  (`Accessible.GetRole`). A static or label child is not a change. A removal
  counts only when no such child is added at its index within 50 ms to balance
  it. GTK 4 adds a label when that X11 grab deactivates its window.

  A switch to another window of the same app arrives as that app's window
  activation.

See
[App identity across platforms](../reference/configuration.md#app-identity-across-platforms-bundle_id).

On macOS, Neru checks for Mission Control once a second and on every Space
change while `hints.detect_mission_control` is on. Each release has its own
sign:

- macOS 27: in the window list, WindowManager covers a display at layer 19 and
  draws the Spaces bar along its top edge at layer 14. App Expose also covers
  the display, but has no Spaces bar.
- macOS 26: the Dock's accessibility tree has a child group with the
  identifier `mc`. App Expose, Show Desktop and the Apps launcher do not add
  that group. macOS 27 never adds it.

The Dock's own full-display window cannot tell, because it stays on screen
whenever the Dock is visible.

WindowManager draws Mission Control's windows and Spaces bar, so hints read its
tree while Mission Control is up. WindowManager lists the windows of all
desktops. A thumbnail counts only while its window is on screen. The window is
named by an undocumented `wid` attribute.

A Spaces bar button reports its center as its
position, so Neru moves its frame back by half its size. While the bar is
collapsed those centers lie above the screen, so its desktops get hints only
once it expands.

**Global hotkeys on Wayland** use an evdev keyboard proxy
([ADR 0014](../adr/0014-the-wayland-keyboard-is-a-proxy.md)) that needs the
`input` group and a CGO build. With `/dev/uinput` writable, the focused app
does not see a matched chord. Without it, the app gets the chord too. If
either requirement is missing, Neru warns once with the fix and the fallback,
which is to bind `neru <mode>` in the compositor.

**Native alerts on Linux** are critical notifications with no expiry, sent to
the session's notification daemon over D-Bus. With no notification daemon they
report `ERR_NOT_SUPPORTED`, and `neru doctor` says what to install.

**Smooth cursor animation** is off by default on all platforms
(`smooth_cursor.move_mouse_enabled`). Clicks stay instant. Actions that depend
on the cursor position wait for the animation to finish.

## Input injection

Clicks, presses, releases, moves, drags and scrolls behave the same on all
platforms. The [implementation matrix](#implementation-matrix) names the API
each one uses. KDE reaches libei through the
`org.freedesktop.portal.RemoteDesktop` portal. A modified scroll holds the real
key on Linux and Windows. A backend that cannot send the modifier returns
`ERR_NOT_SUPPORTED`. Neru releases held mouse buttons when it returns to idle.

On Windows, a move while a button is held is sent as a short relative glide,
because apps such as Windows Terminal select text only from that motion. Linux
backends warp the pointer and let the compositor infer the drag. macOS posts
every move while a button is held as a drag event, the move onto a release
point included, because WebKit extends a selection only from drag events.

## Keyboard capture and hotkeys

| Aspect                | macOS                  | Linux X11               | Linux Wayland                            | Windows                 |
| --------------------- | ---------------------- | ----------------------- | ---------------------------------------- | ----------------------- |
| **In-mode capture**   | `CGEventTapCreate`     | `XGrabKeyboard`         | evdev proxy (uinput re-emit), wl-keyboard fallback | `WH_KEYBOARD_LL`        |
| **Global hotkeys**    | One shared CGEventTap  | `XGrabKey`              | Chord matcher on the evdev proxy         | `RegisterHotKey`        |
| **Modifier passthrough** | event tap forwards or blocks | none, grab is all-or-nothing | evdev proxy only              | `WH_KEYBOARD_LL` forwards or blocks |

**A held global hotkey** is one press and one release on all platforms.
`[held_repeat]` repeats between the two.

**A global chord while a mode is active.** `[hotkeys]` bindings keep working
inside a mode. The mode's own binding for the same chord wins. Only chords
with Ctrl, Alt or Cmd and function keys (Shift allowed) fall through, because
any other bare key is a hint label or grid key. On macOS a bare text key bound
in `[hotkeys]` still fires inside a mode, because its hotkey tap runs ahead of
the mode's. On Linux the mode holds the keyboard, so a chord bound in the compositor
cannot fire while a mode is open.

**Keys Neru types while a mode is open.** Vim mode types into the focused app
while the mode holds the keyboard. An X11 key event has no origin, so under
the grab each typed key would come straight back to Neru. The X11 tap releases
the grab for each key, sends it through XTest, and grabs again once the server
has handled it. A key the user presses in that moment goes to the app.

The Wayland evdev proxy does not grab Neru's own devices. macOS and Windows
tag injected keys. The wl-keyboard fallback takes the keyboard through Neru's
own overlay surface, where typed keys also come back to Neru. A key sent
through uinput or the compositor gives no sign of when it has reached the app,
so Neru cannot release the keyboard for it. There the tap reports that keys do
not reach the app, and vim mode refuses each edit before it clicks or types.

**A lone Alt or Win tap on Windows** opens the menu bar or Start. Neru taps
the unassigned virtual key 0xE8 next to each Alt or Win press or release it
sends, for a held modifier or a sticky one. While sticky modifiers are on, the
keyboard hook also taps it before each Alt or Win release the user makes. It
taps on the release because a key sent from inside the hook arrives ahead of
the event the hook is handling.

**A lone modifier tap on Wayland** opens the launcher in KWin and Mutter when
the modifier is Super, and fires a Hyprland release bind. While sticky
modifiers are on, the evdev proxy taps an unbound key, normally `KEY_F15`,
before each modifier release Neru reads as a sticky toggle, so the compositor
reads the tap as a chord. Neru taps F15 before each modifier release it sends
through libei too. ADR 0014 says which key and why. The overlay keyboard
fallback has no proxy, so a tap there still reaches the compositor.

**One key, one name.** Each backend names a key by the character it types
without Shift, or by keysym name when it types none. So Shift plus the `;` key
is `Shift+;` everywhere. Every tap also sends the character the key types
with Shift (`tap.TypedKeySource`). Hint search and vim type it, and a binding
written with it (`Shift+:`) still matches until v2, which removes that
spelling. On a non-QWERTY layout, a `[hotkeys]` chord binds the key that types
its character without Shift on the reference layout. A layout is ASCII-capable
when its letter row types ASCII.

- **X11**: the active layout if ASCII-capable, else the first ASCII-capable
  layout in the keymap, else the active layout. Read when a mode starts.
- **Wayland**: the first ASCII-capable layout of the compositor's keymap, else
  the active layout. The compositor shows the active layout only to the
  focused client, so with two Latin layouts such as `us` and Dvorak, bindings
  stay on the first.
- **Windows**: letters and digits use virtual-key codes, fixed on every
  layout. Punctuation and the other characters on VK_OEM keys, such as `é` on
  Hungarian, follow the X11 rule. The foreground window's layout counts as
  active, and the installed layouts are the fallback. Neru re-registers
  hotkeys within a second of a change. Neru names a dead key by its accent,
  as on macOS (`^` on German). Vim types it back in insert mode, so accents
  still compose. A key with no name goes to the app and still ends a sticky
  modifier tap.
- `general.kb_layout_to_use` forces the reference: an XKB layout name on Linux,
  which the X11 `[hotkeys]` grab also follows, or a keyboard layout identifier
  on Windows.

`action feed` places a lone character by the layout too, at its base or Shift
level. X11 looks it up in the active group with XKB, since XTest types in that
group. Wayland looks it up in the reference layout of a keymap that Neru reads
over its own connection at startup. That lookup ignores
`general.kb_layout_to_use`. The wlroots virtual keyboard uploads a US keymap, so it keeps US codes. Anything
not found, named keys included, uses the US table. Windows looks it up with
VkKeyScan in the daemon thread's layout. A non-ASCII character first takes the
VK_OEM key that the reference layout names after it, and so does an ASCII one
while the reference layout is the active one. So `í` on Hungarian types from
its own key, not as AltGr+J, and the dead `^` on German types from its own key.

With `us,ru` or `ru,us`, bindings, hint labels and grid keys stay on their
physical keys while Russian is active. Caps Lock, NumLock and AltGr still pick
the level, and Shift does for the typed character. Modifiers are read from the
active layout, where remaps such as `ctrl:swapcaps` live. `ISO_Left_Tab` maps
back to `Tab`, so the default `Shift+Tab` hint binding fires.

**Modifier passthrough.** In a mode Neru captures the keyboard, so unbound
shortcuts do not reach the app. `general.passthrough_unbounded_keys` lets
unbound Ctrl, Alt and Cmd chords through, and
`general.should_exit_after_passthrough` exits the mode afterwards. Neither
X11 nor the Wayland wl-keyboard fallback supports it. On X11 it warns once at
load, and `neru doctor` lists it under `platform_support`.

## Accessibility and hints

| Aspect                  | macOS                                       | Linux                                              | Windows                              |
| ----------------------- | ------------------------------------------- | -------------------------------------------------- | ------------------------------------ |
| **Backend**             | AXUIElement                                 | AT-SPI over D-Bus                                  | UI Automation                        |
| **Traversal**           | Full recursive walk of the accessibility tree, to `hints.max_depth` | One Collection query of the active window at the default or unlimited `hints.max_depth`, a recursive walk to it below the default, or when the toolkit lacks Collection, node capped | One `FindAll` of the control view at the default or unlimited `hints.max_depth`, a control-view walker to it below the default |
| **Sources collected**   | Frontmost + all windows, popovers, menubar, dock, notification center, Stage Manager, PIP | Active window only          | Foreground window's control view     |
| **Strategies**          | `axtree` (default), `vision`, `contour` and `segment`, incl. per-app overrides | `axtree`, `vision`, `contour` and `segment` | `axtree`, `vision`, `contour` and `segment` |
| **Popovers / menus**    | dedicated detection                      | only if inside the active window                | none                              |
| **Element text** (title, description, value) | `AXTitle`, `AXDescription`, `AXValue` when it is a string | `Name`, `Description`, and `Text.GetText` for the entry and spin button roles, never password text | `Name`, `HelpText`, and the Value pattern's value, never a password field's |
| **Disabled elements** | skipped when `AXEnabled` is false | skipped without the ENABLED or SENSITIVE state, since GTK 4 sets only SENSITIVE. The Collection query asks for ENABLED, and GTK 4 has no Collection | skipped when `IsEnabled` is false, before their text is read |
| **`ignore_clickable_check`** | skips the press-action, enabled, hidden and hit tests. The role filter still applies | skips the ENABLED or SENSITIVE test. The Collection query then asks only for SHOWING | skips the `IsEnabled` test |
| **Element bounds** | cut to the window frame (the active screen for the menu bar and app-level roots like the Dock) and any scroll area around it, so the hint, hit test and click use the center of the part that shows. An element outside the window or its scroll area is dropped | cut to the window frame when the frame is known. An element entirely outside keeps its bounds, since GTK 3 puts an open menu's items under the window, past its edge | cut to the window frame, itself cut to the desktop, when the frame is known. An element outside it is dropped |
| **`visible_check_enabled`** | hit-tests each element's center and keeps it when the hit is the element or inside it | `GetAccessibleAtPoint` from the window down to the deepest element at the center, then `Parent` up from it. The app answers from its own widgets, so other windows never count. A window that answers nothing (GTK 4), or a lookup or parent read that fails, keeps the element | `ElementFromPoint` at the center, then the control-view walker up from the hit. A failed hit-test keeps the control |
| **Element identifier and focus** (`neru query hints` only) | `AXIdentifier` and `AXFocused`, in the attribute batch every element gets | `AccessibleId` and the FOCUSED state, read only for the query | `AutomationId` and `HasKeyboardFocus`, cached only for the query |

On Linux, coverage depends on each app exposing AT-SPI. On Windows, an element
an app exposes only in UI Automation's raw view gets no hint. Where the tree is
thin, use the `vision`, `contour` or `segment` strategy. Fix a missing element with a role
or filter setting ([Clickable roles](../reference/configuration.md#clickable-roles)).

**Chromium and Electron apps on Linux** hide their web content from AT-SPI by
default. Launch them with `--force-renderer-accessibility`. Native GTK and Qt
apps and Firefox need no flag.

**Window-origin offset on Wayland.** AT-SPI positions of native Wayland
clients are window-relative, so Neru asks the compositor for the window's
screen origin. When it gets one, it reads element positions in window
coordinates and adds the origin, less the frame's own window position. When it
gets none, it reads screen coordinates and uses them as they are. That is
correct on X11 and for XWayland clients.

Neru makes the choice per scan
because GTK 4 reports a zero origin for every element in screen coordinates.
Native Firefox, Chromium, Qt and GTK 3 clients report the same numbers in
both, measured on niri.

| Compositor | Source                                                       | Limits                                                                                                                    |
| ---------- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------- |
| KDE / KWin | KWin script reporting focused-window geometry over D-Bus     | Reports on activation and on the focused window moving, resizing or going away. Neru reinstalls the script when KWin restarts. A drag reports its final rectangle. |
| niri       | `niri msg -j focused-window` / `focused-output`              | The origin is the tile position plus `window_offset_in_tile`, the border. On niri 26.04 and earlier, **tiled** windows expose no on-screen position ([niri#2381](https://github.com/niri-wm/niri/issues/2381)), so hints are misaligned there. Releases after 26.04 report them ([niri#4711](https://github.com/niri-wm/niri/pull/4711)). |
| Sway       | `swaymsg -t get_tree`                                        | none                                                                                                                       |
| Hyprland   | `hyprctl -j activewindow`                                    | none                                                                                                                       |
| GNOME      | GNOME Shell extension reporting the focused window's frame over D-Bus | The daemon installs and enables the extension. The shell loads it at the next login. |
| Anything else (X11, River, Wayfire) | none                                                | X11 needs none, because AT-SPI already reports screen positions there. The rest report no origin, so hints stay window-relative. |

Without an origin, positions stay unoffset. Neru warns when a compositor
command fails or returns invalid output. The same sources scope vision,
contour and segment detection, `neru action move_mouse --window`, and grid, recursive grid
or bisect with `--capture-scope window`. River and Wayfire report
`ERR_NOT_SUPPORTED` for these.

## Overlay rendering

| Aspect                | macOS                                    | Linux X11                              | Linux Wayland                                   | Windows                            |
| --------------------- | ---------------------------------------- | -------------------------------------- | ------------------------------------------------ | ---------------------------------- |
| **Window type**       | NSPanel, borderless non-activating       | override-redirect X11 window           | `wlr_layer_shell_v1` overlay surface             | `WS_POPUP` HWND                    |
| **Rendering**         | CoreAnimation (GPU)                      | Cairo (CPU)                            | Cairo (CPU)                                      | Direct2D on DirectComposition (GPU), GDI fallback (CPU) |
| **Click-through**     | yes                                      | yes                                    | yes                                              | yes                                |
| **Window identity**   | panel title `neru-overlay`               | `WM_CLASS` and name `neru-overlay`     | layer-shell namespace `neru-overlay`             | window class `neru-overlay`        |
| **HiDPI**             | per-display backing scale                | `Xft.dpi`, one global factor           | `wl_output` scale + fractional scale             | per-monitor DPI                    |
| **Multi-monitor**     | per-display, live screen changes         | every monitor, live RandR hotplug      | one surface per output (max 16), live hotplug    | live display hotplug               |

Window identity is what a window manager or compositor rule can match, for
example to exclude the overlay from a screenshot tool or tiling rule. Grid
cell sizes and `recursive_grid.min_size_width` and `min_size_height` are in
apparent units, so a grid looks the same size on a scaled display. So are
`move_mouse_relative` deltas, the held-key glide step and
`smooth_cursor.duration_per_pixel`, so the cursor travels as far.

## Mode coverage

Mode logic is shared. Only these rows differ, by rendering or element discovery.

| Mode              | Feature                        | macOS                      | Linux                      | Windows                     |
| ----------------- | ------------------------------ | -------------------------- | -------------------------- | --------------------------- |
| **Hints**         | Element discovery              | full AX tree            | AT-SPI, toolkit-dependent | UIA, control view only |
| **Hints**         | `vision` strategy + per-app overrides | Vision framework, text and rectangles | tesseract for text, the contour detector for rectangles | `Windows.Media.Ocr` for text, the contour detector for rectangles, no confidence |
| **Hints**         | Label arrow / tail             | NSBezierPath            | Cairo triangle          | triangle |
| **Scroll**        | Smooth scroll animation        | continuous              | continuous (X11: whole notches) | 120ths of a notch |
| **Monitor select**| Whole mode                     | native panels           | Cairo panels            | one layered window per display |
| **Vim**           | Whole mode                     | Vision line reads with per-character boxes, CALayers on the shared window | tesseract character boxes placed by their ink, Cairo on the shared overlay | Windows.Media.Ocr word boxes split into characters by their ink, the shared overlay window |

On macOS vim mode's accurate read runs in a helper process. It is the same
binary, started with the hidden `read-text-lines` command for each read. The
daemon sends it the captured pixels through a pipe.

The first time Vision sees a script, it compiles a model for it. That takes
seconds, and all other reads in the process wait for the compile. So the
daemon itself runs only fast reads. Vision caches the compiled models, keyed
by the app's bundle ID (or its executable's name) and the macOS build. So the
compile runs again after an install, a macOS update or a renamed binary, but
not after a rebuild.

The vision adapter has the helper read a sample of Latin, Arabic, Devanagari
and Chinese text, which compiles all of those models. This starts at launch
when the configuration can open vim mode, and otherwise at the first vim
session. Vim mode's accurate reads wait for it, so the same models are not
compiled in a second process.

The rest is the same on all three, including label placement, the
search badge, label sizing, virtual pointer indicators, transition animations,
the recursive-grid sub-key preview, and what an open subgrid shows.
The cursor-replacement virtual pointer is a [platform exclusive](../reference/platform-support.md#platform-exclusives).


## Wayland desktops

How each Wayland desktop reaches the capabilities Neru needs, as measured on
the versions named. The user-side setup is in
[Linux desktops](../guide/linux-desktops.md).

### KDE Plasma (KWin 6.6.4)

Pointer and keyboard input go through libei and the RemoteDesktop portal, and
screen capture through the ScreenCast portal over PipeWire. Neru installs a
KWin script that reports focused-window geometry, and reinstalls it when KWin
restarts. The PipeWire stream is open only for the length of a capture.

| Protocol                           | Purpose                   | KWin 6.6.4 |
| ---------------------------------- | ------------------------- | ---------- |
| `zwlr_layer_shell_v1`              | Overlay surfaces          | yes (v5)   |
| `zxdg_output_manager_v1`           | Screen geometry           | yes (v3)   |
| `zwlr_foreign_toplevel_manager_v1` | Focused-app app_id        | yes (v3)   |
| `zwlr_virtual_pointer_v1`          | Pointer move / click      | **no**     |
| `zwp_virtual_keyboard_manager_v1`  | Sticky-modifier injection | **no**     |
| `org_kde_kwin_fake_input`          | KWin-native emulation     | **no**     |
| `zwlr_screencopy_manager_v1`       | Screen capture            | **no**     |

To verify injected input, run
`qdbus org.kde.KWin /KWin org.kde.KWin.showDebugConsole`. Its Input Events tab
shows Neru's events with an "Unknown" device, which is libei.

### COSMIC (cosmic-comp 1.6.0)

Overlays, screen geometry and sticky modifiers use the shared Wayland client.
The focused app and window geometry come from `ext_foreign_toplevel_list_v1`
and `zcosmic_toplevel_info_v1`. Pointer input and screen capture use the
portals, as on KDE.

| Protocol                           | Purpose                   | cosmic-comp |
| ---------------------------------- | ------------------------- | ----------- |
| `zwlr_layer_shell_v1`              | Overlay surfaces          | yes (v5)    |
| `zxdg_output_manager_v1`           | Screen geometry           | yes (v3)    |
| `zwp_virtual_keyboard_manager_v1`  | Sticky-modifier injection | yes         |
| `ext_foreign_toplevel_list_v1`     | Focused-app app_id, title | yes (v1)    |
| `zcosmic_toplevel_info_v1`         | Activated state, geometry | yes (v3)    |
| `zwlr_virtual_pointer_v1`          | Pointer move / click      | **no**      |
| `zwlr_foreign_toplevel_manager_v1` | (wlr toplevel manager)    | **no**      |
| `zwlr_screencopy_manager_v1`       | Screen capture            | **no**      |

### wlroots compositors

Neru caches the pointer position and sets a known one at startup with a brief
pointer wiggle. On Hyprland it reads `hyprctl` instead. Modified scroll on
Hyprland goes out on the uinput wheel.

### GNOME (Mutter 50.4)

Pointer input and screen capture use the portals. GNOME grants the keyboard
with the pointer. Keyboard capture and hotkeys use the evdev proxy only, with
no compositor fallback. The overlay is an X11 window on Xwayland. The Neru
GNOME Shell extension `neru@y3owk1n.github.io` reports the focused window's
app id, title and frame over D-Bus. It reads only
`global.display.focus_window`.

| Protocol                           | Purpose                   | Mutter 50.4 |
| ---------------------------------- | ------------------------- | ----------- |
| `zxdg_output_manager_v1`           | Screen geometry           | yes (v3)    |
| `zwlr_layer_shell_v1`              | Overlay surfaces          | **no**      |
| `zwlr_virtual_pointer_v1`          | Pointer move / click      | **no**      |
| `zwp_virtual_keyboard_manager_v1`  | Sticky-modifier injection | **no**      |
| `zwlr_foreign_toplevel_manager_v1` | Focused-app app_id        | **no**      |
| `ext_foreign_toplevel_list_v1`     | Focused-app app_id        | **no**      |
| `zwlr_screencopy_manager_v1`       | Screen capture            | **no**      |
