# Platform support

What works on macOS, Linux and Windows, and what does not. How each platform
implements it is in the contributor docs.

## Platform status

| Platform | Status     | Default `Primary` | Ships as                          |
| -------- | ---------- | ---------------- | --------------------------------- |
| macOS 14+     | **Stable** | `Cmd`            | `Neru.app`, codesigned            |
| Linux    | **Beta**   | `Ctrl`           | Binary and install script         |
| Windows 10+  | **Beta**   | `Ctrl`           | Binary and install script         |

On Linux, Neru supports X11 and the Wayland desktops listed in
[Linux setup](../guide/linux.md#supported-desktops).

### What the labels mean

- **Stable**: fully featured and proven in daily use. A gap here is a bug.
- **Beta**: ready for daily use, and every mode works as on a stable platform.
  Something is still missing, or what is there is proven only by CI.
- **Alpha**: core navigation works, but hint coverage is incomplete and per-app
  config does not re-apply on focus change.

Windows has one known gap and Linux has two, under [Known gaps](#known-gaps).
Both stay Beta because they are proven by CI more than by daily use. A Beta
platform becomes Stable after six releases in a row with no bug filed against
it alone.

## Capability matrix

**Legend:** ✅ works · ⚠️ works with a limit, see the note · ❌ not available ·
➖ macOS only, see [Platform exclusives](#platform-exclusives)

| Capability                     | macOS | Linux X11 | Wayland (wlroots) | Wayland (KDE) | Windows |
| ------------------------------ | :---: | :-------: | :---------------: | :-----------: | :-----: |
| Grid, recursive grid, bisect   | ✅    | ✅        | ✅                | ✅            | ✅      |
| Hints from the accessibility tree | ✅ | ⚠️ ¹     | ⚠️ ¹              | ⚠️ ¹          | ⚠️ ¹    |
| Hints from OCR (`vision`)      | ✅    | ⚠️ ²      | ⚠️ ²              | ⚠️ ²          | ⚠️ ²    |
| Hints from shapes (`contour`)  | ✅    | ✅        | ✅                | ✅            | ✅      |
| Hints from layout (`segment`)  | ✅    | ✅        | ✅                | ✅            | ✅      |
| Hint search                    | ⚠️ ³  | ⚠️ ³      | ⚠️ ³              | ⚠️ ³          | ⚠️ ³    |
| Menu bar, Dock and other system surfaces in hints | ✅ | ➖ | ➖          | ➖            | ➖      |
| Scroll mode                    | ✅    | ✅        | ✅                | ✅            | ✅      |
| Monitor select                 | ✅    | ✅        | ✅                | ✅            | ✅      |
| Vim mode                       | ✅    | ⚠️ ¹⁶     | ⚠️ ¹⁶             | ⚠️ ¹⁶         | ⚠️ ¹⁷   |
| Clicks, drag, modified clicks  | ✅    | ✅        | ✅ ⁴              | ✅ ⁴          | ✅      |
| Smooth cursor and held-key glide | ✅  | ✅        | ✅                | ✅            | ✅      |
| Smooth scroll                  | ✅    | ⚠️ ⁵      | ✅ ⁵              | ⚠️ ⁵          | ✅      |
| Global hotkeys                 | ✅    | ✅        | ⚠️ ⁶              | ⚠️ ⁶          | ✅      |
| Modifier passthrough           | ✅    | ❌        | ⚠️ ⁶              | ⚠️ ⁶          | ✅      |
| Sticky modifiers, `action feed` | ✅ ¹⁸ | ✅ ¹⁸    | ✅ ¹⁸             | ✅ ¹⁸         | ✅ ¹⁸   |
| Copy a hint's text (`copy_text`) | ✅ ¹⁵ | ⚠️ ¹⁴ ¹⁵ | ⚠️ ¹⁴ ¹⁵         | ⚠️ ¹⁴ ¹⁵     | ✅ ¹⁵   |
| Per-app config                 | ✅    | ✅        | ⚠️ ⁷              | ⚠️ ⁷          | ✅      |
| Screen capture for hints       | ✅    | ⚠️ ¹²     | ⚠️ ¹²             | ⚠️ ⁸ ¹²       | ✅      |
| Tray icon                      | ✅    | ✅        | ✅                | ✅            | ✅      |
| Notifications                  | ✅    | ⚠️ ⁹      | ⚠️ ⁹              | ⚠️ ⁹          | ⚠️ ¹¹   |
| Alerts                         | ✅    | ⚠️ ⁹      | ⚠️ ⁹              | ⚠️ ⁹          | ✅      |
| Login service (`neru services`) | ✅   | ⚠️ ¹⁰     | ⚠️ ¹⁰             | ⚠️ ¹⁰         | ✅      |
| Hide the system cursor         | ✅    | ➖        | ➖                | ➖            | ➖      |
| Hide overlays from screen share | ✅   | ❌        | ❌                | ❌            | ⚠️ ¹³   |

COSMIC matches the KDE column. GNOME matches it too, except that per-app
config and window positions need the Neru GNOME Shell extension, see
[GNOME](../guide/linux-desktops.md#gnome-wayland).

### Notes

¹ **Hint coverage depends on the app.** Linux reads AT-SPI, and each app
decides what it exposes. Chromium and Electron apps need
`--force-renderer-accessibility`. Windows misses elements an app exposes only
in UI Automation's raw view. Where hints are thin, use `vision`, `contour`,
`segment` or a grid mode. On some Wayland compositors hints in native apps can
be offset, see
[wlroots compositors](../guide/linux-desktops.md#wlroots-compositors).

On Linux, the `identifier` that `neru query hints` reports is empty for GTK 3
apps, which set no AT-SPI `AccessibleId`. GTK 4 apps report no screen
positions, so Neru places their hints only where it can read the window's
position. On X11, and on Wayland wherever Neru gets no window position, their
hints stack at the top-left corner.

`hints.visible_check_enabled` keeps every element in GTK 4 apps, which do not
support the hit-test. Elsewhere on Linux it drops only elements that something
else in the same window covers. The app runs the hit-test itself, so it does
not see other windows, on X11 or Wayland.

² **Text and shapes come from two engines.** Linux (tesseract) and Windows
(`Windows.Media.Ocr`) read the words, and the `contour` detector finds button
shapes in the same frame. It uses its shipped thresholds, not
`[hints.contour]`. It scores every shape one, so the `*_confidence` options
never drop a shape. Windows also needs an OCR language pack, and it ignores
the `*_confidence` options for words too. Neru does not log or store
recognized text.

³ **Hint search reads the keys Neru captures**, the same way on every
platform, so an input method never sees them. You find text in another script
by typing its romanization, so `shenzhen` finds 深圳 and `boris` finds Борис.
Japanese kanji match by their Chinese reading. On macOS and Windows a shifted
key types what a US layout puts on that key. A layout with other characters
there, such as the digits on AZERTY, cannot type them. Linux types what the
key gives with Shift on the reference layout.

On macOS the search also matches text inside an element, such as the labels
of a list row. Linux and Windows search only the element's own title,
description and value.

⁴ **Modified clicks on Wayland** need a writable `/dev/uinput`, see
[Linux setup](../guide/linux.md#setup-steps).

⁵ **Smooth scroll granularity.** X11 animates in whole wheel notches. On
Wayland each app scales the distance, so one `scroll_step` moves apps
different distances. On niri, Firefox moved about five times as far as
Epiphany. X11 scrolling is untested on hardware. On Hyprland a scroll with a
modifier held moves in whole notches.

⁶ **Wayland hotkeys and passthrough** need the `input` group, see
[Linux setup](../guide/linux.md#setup-steps). Without it, bind modes in your
compositor.

⁷ **Wayland identifies apps by `app_id`**, which is what `bundle_id` matches,
see [App identity](configuration.md#app-identity-across-platforms-bundle_id).

⁸ **KDE asks once before the first screen capture**, see
[Screen-sharing consent](../guide/linux-desktops.md#screen-sharing-consent).

⁹ **Linux alerts and notifications need a notification daemon**, such as mako
or dunst, running or D-Bus activatable. Alerts arrive as notifications, not
dialogs. Without a daemon, both report that they are not supported, and the two
startup alerts go to stderr.

¹⁰ **The login service needs systemd.** On runit, OpenRC or s6, run
`neru launch` from your session.

¹¹ **Windows notifications are balloons on the tray icon**, so with
`systray.enabled = false` they report that they are not supported. Alerts are
dialogs and need no tray.

¹² **Linux takes Neru's overlay off the screen for each capture**, because no
Linux display server can leave one window out of it. While a mode is open, a
hints refresh or [`neru action snap`](cli.md#neru-action-snap) with `vision`,
`contour` or `segment` clears the overlay. It waits for the compositor to draw
a frame without it, captures, and puts it back. The overlay is gone for that
long, at least one frame. The click indicator stays in the capture.

Windows before Windows 10 version 2004 captures the overlay. There, snap
refuses those strategies with `ERR_NOT_SUPPORTED` while a mode is open, and a
hints refresh takes the labels off before it captures. macOS and newer Windows
leave the overlay out of the capture.

¹³ **Windows hides the overlay from every capture**, screenshots and
recordings as well as screen shares, while it stays on the monitor. It takes
Windows 10 version 2004 or later, and an earlier build leaves the overlay in
the share.

¹⁴ **Linux copies through a command-line tool**, since setting the clipboard
needs a process that keeps serving it. [Linux setup](../guide/linux.md#runtime-libraries)
names the tools to install. Without one, `neru action copy_text` fails with
`ERR_NOT_SUPPORTED`, and a copy from hints mode copies nothing and logs a
warning. Neru looks for the tool on every copy, so one installed while it runs
works right away.

¹⁵ **How `copy_text` reads a hint found on screen differs by platform.**
On macOS, hints mode places those hints from one read of the whole screen.
That read gets small text wrong and reads only Latin script. While hints mode
is open, `copy_text` reads the hint's box again and copies that. This second
read also gives `contour` and `segment` hints, which have no text, something
to copy. Once hints mode has closed, as for an `--on-exit` copy after a click,
it copies what the hints pass read.

Once text recognition is prepared, the second read also reads Chinese,
Japanese, Korean and other scripts. Neru prepares it at launch when a binding,
hook or macro in the config opens vim mode. Otherwise the first `copy_text`
starts the preparation, and `copy_text` reads only Latin script until it is
done.

Linux and Windows always copy what the hints pass read, since their OCR reads
small UI text word for word from the whole screen. `contour` and `segment`
hints there have nothing to copy.

¹⁶ **Linux vim mode reads Latin script, plus the languages in other scripts
the daemon's locale names** in `LANGUAGE`, `LC_ALL`, `LC_MESSAGES` or `LANG`,
such as Chinese or Russian, when their tesseract data is installed beside
`eng.traineddata`. Only the accurate read reads them, so until it finishes a
line in one of those scripts shows as noise. Vim mode reads a line that mixes
English with a word of Russian or Arabic as English.

tesseract reads Korean less reliably than Chinese and Japanese, so a Korean
line can come back in pieces. It reads 「 and 」 as Latin letters. Its
`tessdata_fast` models misread more than the standard ones distributions ship.

On niri 26.04 and earlier, a tiled window gives no bounds, as on the other
compositors under
[wlroots compositors](../guide/linux-desktops.md#wlroots-compositors). Vim
mode then reads the whole screen. Floating the window reads just the window.
Later niri releases report tiled windows too.

On Wayland, edits and typing need the keyboard proxy, which needs a readable
`/dev/input` and a writable `/dev/uinput`. Without it, Neru holds the keyboard
through its overlay while a mode is open, and a key it typed would come back
to it. So without the proxy, while a mode is open, vim mode refuses each edit
and says why in its status line. `action feed` is refused too.

¹⁷ **Windows vim mode reads two languages at most.** The fast read uses the
first language in the account's list that has an OCR pack, since
Windows.Media.Ocr builds its engine from that list. The accurate read also
reads with the first Chinese, Japanese or Korean language in the list when
its OCR pack is installed. That language can stay below English, so apps keep
their English menus. Until the accurate read finishes, a line in that
language shows as noise or is missing.

The Chinese engine reads small text less reliably at 100% scaling than at
200%. Other packs further down, such as Russian below English, go unused. The
engine gives a box for each word only, so vim mode places each character by
its ink. In a word whose letters touch, the cursor can sit a little off a
character.

¹⁸ **`action feed` types a character with your keyboard layout on Linux and
Windows**, adding Shift when the layout needs it, so `1` works on French
AZERTY. macOS presses the key a US keyboard has in that place. On Linux, X11
uses the active layout and Wayland uses the first Latin one, since the
compositor tells only the focused window which layout is active. On Linux, a
character behind AltGr still goes on the US key, and so does every character
on wlroots without a writable `/dev/uinput`.

**Windows on ARM** draws overlays with GDI, the CPU fallback, instead of
Direct2D.

**Window rules.** Every overlay window is named `neru-overlay`: the panel
title on macOS, `WM_CLASS` and window name on X11, the layer-shell namespace
on Wayland, and the window class on Windows. Match it to keep overlays out of
a tiling layout or a screenshot tool.

## Platform support per word

Options, mode flags and actions that do nothing on some platform. Writing one
there is not an error, so one config works everywhere. Neru warns once at
load, and `neru doctor` lists them under `platform_support`.

<!-- BEGIN GENERATED PLATFORM SUPPORT: edit the platform_support.go declarations, then run `just gensupportref` -->

| Words | macOS | Linux | Windows | Why |
| ---- | --- | --- | --- | --- |
| `general.hide_overlay_in_screen_share`, `hooks.on_screen_share_hide` | ✅ | ❌ | ✅ | hiding the overlay from a screen share is an NSWindow sharing level on macOS and a display affinity on Windows, with no X11 or Wayland counterpart |
| `hints.include_menubar_hints`, `hints.additional_menubar_hints_targets`, `hints.include_dock_hints`, `hints.include_nc_hints`, `hints.include_stage_manager_hints`, `hints.include_pip_hints`, `hints.include_screen_capture_hints` | ✅ | ❌ | ❌ | the menu bar, the Dock, Notification Center, Stage Manager, picture-in-picture and the screen-capture chrome are macOS surfaces with no counterpart |
| `hints.detect_mission_control`, `hints.on_mission_control_activated`, `hints.on_mission_control_deactivated`, `hooks.on_mission_control_activated`, `hooks.on_mission_control_deactivated` | ✅ | ❌ | ❌ | Mission Control is a macOS concept, so the detection never fires and the hooks never run |
| `grid.prewarm_enabled` | ✅ | ❌ | ❌ | only the darwin grid overlay prewarms its layers, and the other backends draw on demand |
| `hints.vision.minimum_confidence`, `hints.vision.button_min_confidence`, `hints.vision.generic_clickable_min_confidence` | ✅ | ✅ | ❌ | Windows.Media.Ocr reports no per-word confidence, so every word scores one there and a floor keeps everything, while the Vision framework and tesseract score each word |
| `hide_cursor` (action), `show_cursor` (action) | ✅ | ❌ | ❌ | Windows has no equivalent, and a Wayland client may not hide another client's cursor (Wayland is the main Linux stack) |

<!-- END GENERATED PLATFORM SUPPORT -->

## Platform exclusives

Features on exactly one platform, because the others have no way to do them.
Anything else missing is a gap.

| Feature                                   | Platform | Why it is exclusive                                          |
| ----------------------------------------- | -------- | ------------------------------------------------------------ |
| System cursor hide + virtual-pointer replacement | macOS | A Wayland client may not hide another client's cursor. X11 could, but the supported Linux stack is Wayland, so shipping it on one backend would not be parity |
| Secure input detection                    | macOS    | Read through a private macOS API. Neither X11 nor Wayland has the concept |

Linux and Windows have no exclusives.

## Known gaps

A gap is anything you can write that means less on a platform than on macOS.
A boundary is a requirement the platform imposes, not something Neru lacks.

**Linux**: three gaps.

- **Vim mode reads Latin script and the languages the locale names**, with
  their tesseract language data installed. macOS reads every script it knows.
- **A Wayland monitor's resolution or scale change** needs a
  [daemon restart](../guide/troubleshooting.md#restart-the-daemon) before
  overlays fit it again. Plugging in or removing a monitor is tracked live.
- **X11 scrolls in whole 30 px wheel notches**, at most 50 per scroll, so
  `scroll_step` is rounded and `go_bottom` stops after 1500 px.

These are boundaries, not gaps:

- Wayland global hotkeys need the `input` group
  ([Linux setup](../guide/linux.md#setup-steps)).
- On wlroots compositors other than Sway, Hyprland and niri, such as River,
  Wayfire and labwc, the compositor does not report where the focused window
  is. Hints in native apps are offset there, and `--capture-scope window`
  covers the whole screen, see
  [wlroots compositors](../guide/linux-desktops.md#wlroots-compositors).
- GNOME Wayland needs a shell extension for the focused window. X11 cannot do
  modifier passthrough. `neru services` needs systemd.
- A source build with `CGO_ENABLED=0` cannot move the cursor, click, scroll,
  capture keys, draw overlays or run `vision`, and says so once at startup.
  The Linux release binary is built with CGO.
- Neither X11 nor Wayland can leave one window out of a screen share, so
  `general.hide_overlay_in_screen_share` and `neru toggle-screen-share` do
  nothing there.
- `hints.auto_refresh` sees only the changes an app reports over AT-SPI. Qt
  file lists, such as Dolphin's, report no change when files come and go, and
  Qt reports some panels only the first time they appear. A switch to another
  window of the same app counts only when one process owns both windows.

**Windows**: one gap.

- **Vim mode reads two languages at most**, the first in the account's
  language list that has an OCR pack and the first Chinese, Japanese or Korean
  one. macOS reads every script it knows.

These are boundaries, not gaps:

- **Windows running as administrator.** While an elevated app has focus,
  hotkeys fire and the cursor moves. But the mode sees no keys, and each
  click, scroll and injected key is dropped. Running Neru elevated fixes this.
  The cost is an admin token on a process that sees every keystroke, and a UAC
  prompt per manual launch. Neru cannot reach the secure desktop either way.

**macOS**: one gap. `Insert` and `F21` to `F24` validate but never fire,
because macOS has no key code for them. They stay valid so one config works
everywhere.
