# Configuration reference

Every option in `config.toml`, with its type and default. Set only what you
want to change, since anything left out keeps its default.

This page lists facts. To create the file and apply changes, see
[Configuring Neru](../guide/configuring.md). For how bindings combine, see
[How bindings work](../concepts/bindings.md). For ready-made configs, see
[Recipes](../guide/recipes.md).

> [!NOTE]
> A few options do nothing on some platforms, see
> [Platform support per word](platform-support.md#platform-support-per-word).

## Editor support

Neru publishes a JSON Schema for `config.toml`. An editor that reads it
completes keys and flags mistakes while you type.

Without an editor, `neru config validate` reports a misspelled key as a
warning. Neru refuses a wrong type or a malformed color when it loads the file.

Taplo, and the Even Better TOML extension built on it, find the schema through
a comment on the first line of the file:

```toml
#:schema https://raw.githubusercontent.com/y3owk1n/neru/main/schemas/config.schema.json
```

[`neru config init`](cli.md#neru-config-init) writes that line for you,
naming the schema of the version you run. To pin an existing file to your
version, replace `main` with its release tag. Releases from before the schema
have no copy of it, so an editor cannot load the schema from their URL.

## Validation

Neru checks the file each time it loads it, at launch and on every reload.
Each problem it finds is either refused or warned about.

- **Refused.** A TOML syntax error, a wrong type, a malformed color, a value
  out of range, a conflict this page marks as refused, or anything
  [removed in v2](#removed-in-v2). Neru drops the whole file, not just the bad
  line. At launch it prints the error, shows an alert where the platform can
  ([platform support](platform-support.md)), and exits. A reload shows the same
  alert and keeps the config already running, and [`on_config_reload`](#hooks)
  sees `NERU_OK=false`.
- **Warned.** An unknown key, an option that does nothing on this platform, or
  a setting that loads but cannot take effect. The file loads anyway.

`neru config validate` prints both without touching the daemon. The daemon
logs each warning when it loads the file. Why a problem is refused or only
warned about is in [ADR 0002](../adr/0002-severity-tiered-config-validation.md).

### Removed in v2

Neru refuses a file that still uses one of these, and the error names the
replacement. That includes the
[override file](../guide/configuring.md#how-the-layers-combine). Delete the
line there by hand, since `neru config reset` refuses a removed key.

| Removed                                | Use instead                            |
| -------------------------------------- | -------------------------------------- |
| `general.exec_shell`, `general.exec_shell_args` | [`general.shell`](#general)   |
| `hints.on_mission_control_activated`   | [`hooks.on_mission_control_activated`](#hooks)   |
| `hints.on_mission_control_deactivated` | [`hooks.on_mission_control_deactivated`](#hooks) |
| `mouse_down`, `mouse_up` actions       | `left_mouse_down`, `left_mouse_up`               |
| `"Shift+:"`, and any other chord that names the character Shift types | `"Shift+;"`, the key Shift is held with |

## Hotkeys

The syntax and defaults of each hotkey table. When each table applies, and
which one handles a key, is in [How bindings work](../concepts/bindings.md).

### Global hotkeys

```toml
[hotkeys]
"Primary+Shift+Space" = "hints"
"Primary+Shift+W"     = ["action save_cursor_pos", "hints --action left_click"]
```

The key is a chord, `"Mod1+Mod2+Key"`. The value is one
[step](../concepts/bindings.md#what-a-step-can-be) or an array of steps.

**Defaults.** macOS and Windows bind `Primary+Shift+Space` (hints),
`Primary+Shift+G` (grid), `Primary+Shift+C` (recursive grid),
`Primary+Shift+B` (bisect) and `Primary+Shift+S` (scroll). Linux binds none,
see [Getting started](../guide/getting-started.md#bind-your-first-hotkey).

| Modifier  | Aliases                                 |
| --------- | --------------------------------------- |
| `Cmd`     | `Command`, `Super`, `Meta`              |
| `Ctrl`    | `Control`                               |
| `Alt`     | `Option`                                |
| `Shift`   |                                         |
| `Primary` | Set per platform by [`general.primary_modifier`](#general), `Cmd` on macOS and `Ctrl` on Linux/Windows by default |

| Category   | Keys                                                                                                  |
| ---------- | ----------------------------------------------------------------------------------------------------- |
| Letters    | `a` to `z`, `A` to `Z`                                                                                |
| Numbers    | `0` to `9`                                                                                            |
| Symbols    | `` ` ``, `-`, `=`, `[`, `]`, `\`, `;`, `'`, `,`, `.`, `/`                                             |
| Named      | `Space`, `Return`, `Enter`, `Escape`, `Tab`, `Delete`, `Backspace`                                    |
| Navigation | `Up`, `Down`, `Left`, `Right`, `Home`, `End`, `PageUp`, `PageDown`, `Insert` (Linux and Windows only) |
| Function   | `F1` to `F24` (`F21` to `F24` on Linux and Windows only)                                              |

- **Shift with a symbol** names the key, not the character Shift types.
  `Shift` plus the `;` key is `"Shift+;"`, not `"Shift+:"`. Neru refuses a
  file that names the character. That covers every symbol Shift types on a US
  layout, even one with its own key on yours, such as `#` on German or `:` on
  French.
- `Delete` and `Backspace` both name the key that erases to the left. Inside
  a mode the forward-delete key matches them too, including a global
  `[hotkeys]` binding the mode does not bind. Outside a mode a global binding
  fires only from the key that erases to the left.
- The full key list with platform behavior is under
  [`neru action feed`](cli.md#neru-action-feed).

### Merging behavior

| Config                 | Result                    |
| ---------------------- | ------------------------- |
| Section absent         | All defaults used         |
| Section present, empty | All hotkeys disabled      |
| Section has entries    | Merged on top of defaults |

> [!WARNING]
> An empty `[<mode>.hotkeys]` or `[modes.<name>.hotkeys]` also removes the
> default `Escape` binding, so no key leaves that mode until you bind one.
> [`neru idle`](cli.md#neru-idle) still exits it.

Use `__disabled__` to remove one default:

```toml
[hotkeys]
"Primary+Shift+S" = "__disabled__"   # removes default scroll binding
"Ctrl+Space"      = "hints"          # moves hints off its default chord
```

An entry whose only step opens a built-in mode moves that mode's launcher.
Neru drops every default chord that opens the same mode, so in the example
`Primary+Shift+Space` stops opening hints. Bind the default chord again to keep
both. This holds with flags too, as in `"Ctrl+Space" = "hints --action
left_click"`.

Disabling a mode (`enabled = false`) also removes its default launcher hotkey,
and `neru <mode>` then fails with [`ERR_MODE_DISABLED`](ipc.md#response-codes).

### Per-mode hotkeys

`[<mode>.hotkeys]` follows the same [merging rules](#merging-behavior), and
also accepts two-letter sequences such as `gg`. Neru refuses the file when:

- A single key shadows a sequence that starts with it, such as `"g"` in
  `[scroll.hotkeys]` beside the default `"gg"`. The single key always matches
  first, so the sequence could never fire. Disable one of them.
- Two keys you write name the same chord once aliases are resolved, such as
  `"Ctrl+Space"` and `"Control+Space"`. `[hotkeys]` refuses this too. A key
  that matches a default this way replaces the default.

Every built-in mode except `monitor_select` and `vim` ships these, plus the
defaults listed in its own section:

```toml
"Escape"    = "idle"
"Shift+L"   = "action left_click"
"Shift+R"   = "action right_click"
"Shift+M"   = "action middle_click"
"Shift+I"   = "action left_click --state down"
"Shift+U"   = "action left_click --state up"
"Up"        = "action move_mouse_relative --dx=0 --dy=-10"
"Down"      = "action move_mouse_relative --dx=0 --dy=10"
"Left"      = "action move_mouse_relative --dx=-10 --dy=0"
"Right"     = "action move_mouse_relative --dx=10 --dy=0"
```

A binding runs one sequence at a time. A binding is a key in the mode it is
bound in, so the same key bound in two modes runs in each without waiting for
the other.

A press that arrives while the binding's sequence is still running is dropped,
not queued. It is the key repeating, or a second tap during the run. Two copies
of one binding would share the cursor slot their steps save and restore, and
their `left_mouse_down` and `left_mouse_up` steps would interleave on the way
to the application.

So a binding whose sequence sleeps or waits on a mode ignores its own key until
that run finishes. Different bindings do not wait for each other, and nothing
is left to run once the key is released. See [`[held_repeat]`](#held_repeat)
for the cadence this gives a held key.

### Per-app hotkey overrides

`[[<mode>.app_configs]]` overrides `[<mode>.hotkeys]` for `hints`, `grid`,
`recursive_grid`, `bisect`, `vim`, `scroll` and declared modes
(`[[modes.<name>.app_configs]]`), under the same
[merging rules](#merging-behavior).

```toml
[[hints.app_configs]]
bundle_id = "com.brave.Browser"
hotkeys = { "Return" = "action left_click", "Shift+L" = "__disabled__" }
```

An entry applies while its app is focused. Its `hotkeys` merge over the
mode's table, and each other field it sets replaces the mode's value. A field
left out, or a string left empty, keeps the mode's value.

The bool fields have a third state, unset. So an entry can write
`ignore_clickable_check = false` to turn off for one app what `[hints]` turns
on.

Neru refuses two entries in one mode with the same `bundle_id`, compared
regardless of case. It also refuses a field that belongs to another mode, such
as `scroll_step` under
`[[hints.app_configs]]` or `additional_clickable_roles` under
`[[grid.app_configs]]`.

#### Per-app global hotkey overrides

A root-level `[[app_configs]]` entry overrides `[hotkeys]` for one app:

```toml
[[app_configs]]
bundle_id = "com.apple.Terminal"
hotkeys = { "Cmd+Space" = "hints", "Cmd+Shift+Space" = "__disabled__" }
```

#### App identity across platforms (`bundle_id`)

`bundle_id` selects the app for `[[app_configs]]`, every
`[[<mode>.app_configs]]` and `excluded_apps`. To find it on any platform, run
`sleep 3; neru query app` and switch to the app before the three seconds are
up. It prints the exact string Neru matches. What that string is depends on
the platform:

| Platform | Identity Neru matches | How to find it |
| --- | --- | --- |
| macOS | Bundle ID, reverse-DNS, such as `com.apple.Safari` | `osascript -e 'id of app "Safari"'` |
| Linux · X11 | Window `WM_CLASS`, the *class* field | `xprop WM_CLASS`, then click the window |
| Linux · Wayland | Toplevel `app_id` | `swaymsg -t get_tree` (Sway), `hyprctl activewindow` (Hyprland), `niri msg windows` (niri), or your compositor's window inspector |
| Windows | Full path of the focused window's executable, such as `C:\Program Files\Google\Chrome\Application\chrome.exe` | Task Manager, Details tab, right-click the process, **Open file location**, or `(Get-Process chrome).Path` in PowerShell |

Matching is case-insensitive and exact, with no globbing or partial matches.

- Linux identity strings vary by toolkit. Examples are `Google-chrome`,
  `code` and `org.kde.konsole`. Confirm with the commands above.
- On Windows, write the path as a TOML literal string (`'C:\...'`) or double
  every backslash. A copy installed elsewhere, such as under `%LOCALAPPDATA%`,
  needs its own entry. Microsoft Store apps all share the identity
  `ApplicationFrameHost.exe` and cannot be told apart.
- On GNOME under Wayland, no entry matches until the Neru GNOME Shell extension
  loads after your first re-login. See
  [GNOME (Wayland)](../guide/linux-desktops.md#gnome-wayland).

## [macros]

Named action sequences, invoked from any binding with `macro <name> [args...]`.
A macro is written, not recorded.

```toml
[macros]
click_and_exit = ["action left_click --bail-on-error", "idle"]
say = ["exec say \"$1\""]

[hints.hotkeys]
"Enter" = "macro click_and_exit"
"Shift+S" = "macro say hello"
```

A worked example with arguments is in
[Recipes](../guide/recipes.md#add-a-shortcut-for-a-button-an-app-lacks).

- **Names** use letters, digits, `_` and `-`, and start with a letter.
- **Arguments** are positional: `$1`, `$2`, and so on, with `$$` for a literal
  dollar sign. Substitution is textual and happens before the step is split, so
  quote a placeholder that may hold spaces, as in `exec say "$1"`.
- **Arity is checked at load** wherever an action can be written, including
  [hooks](#hooks) and nested `run` or `--on-exit` steps. An
  unknown name or wrong argument count fails `neru config validate`.
- A placeholder cannot be the command word. `"$1 --action left_click"` is
  rejected at load.
- A macro runs as a nested [sequence](../concepts/bindings.md#sequences), so
  it can call other macros, and its failure counts as one failed step to the
  caller.
- A mode's `--action` does not take a macro. Use `--on-exit`.
- Run a macro from outside with
  [`neru macro <name> [args...]`](cli.md#neru-macro).

## [modes]

Modes you declare yourself. A declared mode is a name, an indicator label and a
hotkey table. While it is open, Neru captures the keyboard and looks up each
key in that table. It works as a layer of bare-letter bindings.

```toml
[modes.window]
indicator = "Window"

[modes.window.hotkeys]
"h" = "exec yabai -m window --focus west"
"f" = ["exec yabai -m window --toggle zoom-fullscreen", "idle"]
"s" = "scroll"

[hotkeys]
"Primary+Shift+W" = "mode window"
```

- **Entering.** Use the step `mode <name>` from any binding, macro or `run`, or
  [`neru mode <name>`](cli.md#neru-mode). It accepts only `--toggle`. A step
  naming an undeclared mode is refused at load.
- **Leaving.** `Escape` is bound to `idle` by default (`"Escape" = "__disabled__"`
  removes it). Any binding ending in `idle` or another mode also leaves. Unbound
  Ctrl/Alt/Cmd chords and function keys fall back to `[hotkeys]`, see
  [Which binding wins](../concepts/bindings.md#which-binding-wins), and
  unbound bare keys are swallowed.

### Declared mode options

| Option      | Type   | Default                 | Description                                                                    |
| ----------- | ------ | ----------------------- | ------------------------------------------------------------------------------ |
| `indicator` | string | `""`                    | [Mode indicator](#mode_indicator) text while the mode is open, empty hides it  |
| `hotkeys`   | map    | `{ "Escape" = "idle" }` | The mode's [hotkeys](#per-mode-hotkeys), merged over the default               |

The name is the table key: letters, digits, `_` and `-`, starting with a
letter. Neru refuses the built-in mode names (`hints`, `grid`,
`recursive_grid`, `bisect`, `scroll`, `monitor_select`, `vim`, `idle`) and `mode`. The
indicator style comes
from [`[mode_indicator.ui]`](#mode_indicator).

### Declared mode per-app config

`[[modes.<name>.app_configs]]` takes `bundle_id` and
[`hotkeys`](#per-app-hotkey-overrides).

## [hooks]

Steps Neru runs when something happens, written like any
[binding](../concepts/bindings.md#what-a-step-can-be) and checked at load the
same way.

```toml
[hooks]
on_mode_enter    = "exec sketchybar --trigger neru_mode MODE=\"$NERU_MODE\""
on_mode_exit     = "exec [ \"$NERU_REASON\" = switched ] || sketchybar --trigger neru_mode MODE=idle"
on_config_reload = "exec [ \"$NERU_OK\" = true ] || say 'Neru config did not load'"
```

<!-- BEGIN GENERATED HOOKS: edit internal/domain/event/catalog.go, then run `just genhookref` -->

| Option | Type | Default | Runs when |
| ------ | ---- | ------- | --------- |
| `on_mode_enter` | string/array | none | A mode opens |
| `on_mode_exit` | string/array | none | A mode closes, including on the way into another one |
| `on_select` | string/array | none | A step you take moves a mode's target, such as a hint label, a grid cell or a recursive grid level, or a `snap` moves the cursor |
| `on_app_focus` | string/array | none | Another application comes to the front |
| `on_enable` | string/array | none | Neru resumes, such as on `neru start` |
| `on_disable` | string/array | none | Neru pauses, such as on `neru stop` |
| `on_config_reload` | string/array | none | A config reload finishes, whether or not the new file loaded |
| `on_mission_control_activated` | string/array | none | Mission Control opens. macOS only, needs `hints.detect_mission_control` |
| `on_mission_control_deactivated` | string/array | none | Mission Control closes. macOS only, needs `hints.detect_mission_control` |
| `on_scroll_invert` | string/array | none | Scroll inversion switches on or off |
| `on_screen_share_hide` | string/array | none | `toggle-screen-share` switches on or off. macOS and Windows only, since nothing hides the overlay on Linux |
| `on_cursor_save` | string/array | none | `save_cursor_pos` saves a position |
| `on_cursor_restore` | string/array | none | `restore_cursor_pos` takes a saved position, which empties its slot |
| `on_sticky_modifiers` | string/array | none | A sticky modifier is armed or released. Needs `sticky_modifiers.enabled` |
| `on_monitor_move` | string/array | none | `move_monitor` or `monitor_select` moves the cursor to another display |
| `on_screen_change` | string/array | none | The displays change, such as on a dock, an undock or a wake |
| `on_ready` | string/array | none | The daemon has started and takes hotkeys |
| `on_quit` | string/array | none | The daemon starts to shut down. Runs `exec` steps only |

<!-- END GENERATED HOOKS -->

A reload takes effect from the next event.

`on_select` runs once per step. Zooming a recursive grid three levels runs it
three times, and a `--repeat` mode runs it for each selection. A click from a
mode key such as `Shift+L` is an action that does not move the target, so it
does not run `on_select`. A `snap` that moves the cursor runs it once, with
`NERU_ACTION` set to `snap`, in idle as well as in a mode.

A hook runs for every binding. To run steps after one binding's selection
only, give that binding [`--on-exit`](cli.md#mode-flag-reference). How the
three compare:

- `on_select` runs for every binding, once per step that moves the target.
- `--on-exit` runs for one binding, once, after its action. It never runs on a
  cancel. Its `exec` steps see the variables `on_select` sets, listed below.
- `on_mode_exit` runs on every close, a cancel included.

`--on-exit` and `on_select` both start after the selection, in no set order,
so do not give both a step that opens a mode.

`on_mission_control_activated` and `on_mission_control_deactivated` need
`hints.detect_mission_control = true`. With it off they load, and `neru config
validate` warns that they never run.

### What a hook's steps see

`exec` steps get the event as environment variables. Each is set only for the
events listed beside it.

<!-- BEGIN GENERATED HOOK VARIABLES: edit internal/domain/event/catalog.go, then run `just genhookref` -->

| Variable | Set for | Value |
| -------- | ------- | ----- |
| `NERU_EVENT` | every hook | The event, such as `mode_enter` |
| `NERU_MODE` | `on_mode_enter`, `on_mode_exit`, `on_select` | The mode, named as `neru status` names it |
| `NERU_REASON` | `on_mode_exit` | `completed` after a selection, `switched` when another mode opens in its place, else `canceled` |
| `NERU_ACTION` | `on_mode_exit`, `on_select` | The action the selection ran, such as `left_click`, or `left_click,left_click` for a chain, or `snap` for a snap. `on_mode_exit` sees it only when `NERU_REASON` is `completed`. Unset when it ran none, such as for a binding with no `--action` |
| `NERU_BUNDLE_ID` | `on_app_focus` | The application, as `bundle_id` names it |
| `NERU_OK` | `on_config_reload` | `true` or `false` |
| `NERU_ON` | `on_scroll_invert`, `on_screen_share_hide` | `true` when switched on, else `false` |
| `NERU_SLOT` | `on_cursor_save`, `on_cursor_restore` | The cursor slot, `default` when none was named |
| `NERU_X` | `on_select`, `on_cursor_save` | The x of the position saved, or of the point selected |
| `NERU_Y` | `on_select`, `on_cursor_save` | The y of the position saved, or of the point selected |
| `NERU_MODIFIERS` | `on_sticky_modifiers` | The set held now, such as `cmd,shift`, in the spelling `--modifier` takes. Empty when none is |
| `NERU_MONITOR` | `on_monitor_move` | The display, as `move_monitor --name` takes it |

<!-- END GENERATED HOOK VARIABLES -->

A binding's `--on-exit` steps get the same variables as the `on_select` hook
for that selection, so `NERU_EVENT` is `select`. They are not a hook, so they
do not run while Neru is stopped.

Use them in the command as shell variables, in double quotes, such as
`"$NERU_MODE"`. Neru passes them to the shell as environment variables and
does not write their values into the command text. This matters for
`NERU_BUNDLE_ID`, which the application sets. On X11 any program can set it. A
crafted value such as `x; rm -rf ~` stays plain text and does not run as a
command.

### When a hook runs

- A slow hook does not delay a mode. It runs after the change it reports,
  apart from key handling.
- A busy hook misses events. An event raised while its hook is still running
  does not start that hook again. So a hook cannot keep another program in
  step with every change. Use it to act on an event. The same rule stops
  `on_mode_enter = "grid"` from looping, so it enters grid once.
- Each hook runs once at a time, and hooks for different events can run
  together.
- Two hooks that keep triggering each other loop until the config changes,
  and Neru does not catch it. An example is `on_mode_exit = "hints"` with
  `on_mode_enter = "idle"`.
- While Neru is stopped, the only hooks that run are `on_enable`, `on_disable`,
  `on_ready`, `on_quit`, and `on_mode_exit` for the mode the pause closed.
  Their `exec` steps run even though Neru is stopped. Neru refuses their other
  steps, such as opening a mode, until it starts.
- `on_quit` runs before anything shuts down. Neru runs only its `exec` steps
  and skips the rest, such as a step that opens a mode. `neru config validate`
  warns about each step it will skip. Shutdown waits at most one second for
  the hook, then continues without it.

## [general]

Behavior not tied to one mode.

```toml
[general]
excluded_apps = ["com.apple.Terminal"]
passthrough_unbounded_keys = true
```

| Option                                 | Type   | Default       | Description                                                                                 |
| -------------------------------------- | ------ | ------------- | ------------------------------------------------------------------------------------------- |
| `excluded_apps`                        | array  | `[]`          | Apps where Neru won't activate, by [app identity](#app-identity-across-platforms-bundle_id) |
| `kb_layout_to_use`                     | per platform | `""`    | Keyboard layout keys are named in, as the platform names it (auto if empty). See below      |
| `hide_overlay_in_screen_share`         | bool   | `false`       | Hide overlay in screen sharing apps. On Windows it also leaves the overlay out of screenshots and recordings |
| `passthrough_unbounded_keys`           | bool   | `false`       | Let unbound Cmd/Ctrl/Alt shortcuts pass through                                             |
| `should_exit_after_passthrough`        | bool   | `false`       | Exit mode after a passthrough shortcut                                                      |
| `passthrough_unbounded_keys_blacklist` | array  | `[]`          | Shortcuts to keep consumed when passthrough is on                                           |
| `shell`                                | per platform | see below | The shell and arguments an `exec` step runs, with the command string appended last. See below |
| `primary_modifier`                     | per platform | see below | The modifier `Primary` stands for. See below                                          |

`passthrough_unbounded_keys` and `should_exit_after_passthrough` work on macOS,
Windows and Wayland with the evdev keyboard proxy. X11 cannot pass a grabbed
chord through.

### Per-platform options

`kb_layout_to_use`, `shell` and `primary_modifier` take a separate value on
each platform, so one config file works on all your machines. Write a table
keyed by
`darwin`, `linux` and `windows`:

```toml
[general]
primary_modifier = { darwin = "Cmd", linux = "Super", windows = "Ctrl" }
kb_layout_to_use = { darwin = "com.apple.keylayout.Dvorak", linux = "English (Dvorak)" }

[general.shell]
darwin = ["/bin/zsh", "-lc"]
linux = ["/bin/bash", "-lc"]
```

Or write one value, which every platform takes, such as
`shell = ["/bin/zsh", "-lc"]`.

A platform the table leaves out keeps its default. Neru refuses a key that
names no platform, such as `macos`. Platforms other than macOS and Windows read
`linux`.

To change one entry at runtime, name it, as in
`neru config set general.shell.linux '["/bin/zsh", "-c"]'`. Naming the option
alone, as in `neru config set general.kb_layout_to_use 00010409`, gives every
platform that value.

`shell` is the command line an `exec` step runs, with the step's command string
appended as the last argument. Each entry needs at least one argument. The
entry for the platform Neru runs on has to start with an absolute path. So one
value such as `shell = ["/bin/zsh", "-lc"]` loads on macOS and Linux, and
Windows refuses it.

The default is `["/bin/bash", "-lc"]` on macOS and Linux and
`['C:\Windows\System32\cmd.exe', "/c"]` on Windows. If Windows is installed on
another drive, set the `windows` entry.

`primary_modifier` names the modifier a `Primary` hotkey uses. Each entry is
one of `Cmd`, `Ctrl` or `Alt`, or an alias of one from the
[modifier table](#global-hotkeys). The defaults are `Cmd` on macOS and `Ctrl`
on Linux and Windows. A reload or `neru config set` applies a change at once,
to every `Primary` hotkey in every table.

`kb_layout_to_use` sets which physical key a binding matches. Empty picks a
layout with Latin letters, so bindings stay on the same keys while you type in
another language. To force a layout, set the entry for that platform in the
name the platform uses:

| Platform | Value                                       | Example                      |
| -------- | ------------------------------------------- | ---------------------------- |
| macOS    | Input source ID                             | `com.apple.keylayout.Dvorak` |
| Linux    | XKB layout name, matched regardless of case | `English (Dvorak)`           |
| Windows  | Keyboard layout identifier                  | `00010409`                   |

The `keyboard_layouts` row of `neru doctor` lists the layouts Neru sees, in
this option's form, and the one in use. An unmatched value is reported there and
in the log, and Neru keeps its automatic choice.

## [theme]

Base colors from which all component defaults are derived, set in
`[theme.light]` and `[theme.dark]`. Use solid `#RRGGBB` or `#RGB` (no alpha).
An explicit component color overrides the derived one.

```toml
[theme.light]
accent = "#465FBC"

[theme.dark]
accent = "#6E82D6"
```

| Key             | Role                                                | Light default | Dark default |
| --------------- | --------------------------------------------------- | ------------- | ------------ |
| `surface`       | Translucent fills, badges, indicator backgrounds    | `#EEF2FF`     | `#0A1338`    |
| `accent`        | Borders, lines, primary chrome                      | `#465FBC`     | `#6E82D6`    |
| `accent_alt`    | Active/emphasis states, highlights, virtual pointer | `#0B2377`     | `#8FA2F0`    |
| `on_accent_alt` | Foreground text/icon on `accent_alt` surfaces       | `#F8FAFF`     | `#081022`    |
| `text`          | Foreground text on `surface` backgrounds            | `#17327A`     | `#E8EEFF`    |

### Color format

Every color option takes hex with optional alpha. The alpha byte is
`round(opacity * 255)`, so 95% is `F2` and 70% is `B3`. A color is a string,
or a table with `light` and `dark` keys such as
`{ light = "#AAFF0000", dark = "#AA00FF00" }`. A color you leave out is derived
from `[theme]` and follows the system appearance.

| Format      | Example     | Alpha | Notes              |
| ----------- | ----------- | ----- | ------------------ |
| `#AARRGGBB` | `#FF000000` | Yes   | Recommended format |
| `#RRGGBB`   | `#FF0000`   | No    | Fully opaque       |
| `#RGB`      | `#F00`      | No    | Shorthand          |

### Fonts

Every `font_family` option takes a family name, or one of the generic aliases
`sans`, `serif` and `mono`, which resolve to each platform's own faces. Empty
means sans. On Linux and Windows, a family the system cannot find falls back
to DejaVu Sans or Segoe UI.

## [hints]

Labels clickable elements. The default `axtree` strategy reads the platform
accessibility tree. Three screen-capture strategies cover apps with a thin tree.
Each scans the focused window by default and adds the system surfaces the
`include_*` options ask for.

- `vision`: one OCR pass per activation, so hint search (`--search`) and
  `--split-word` work. What it finds on each platform is in
  [Platform support](platform-support.md#notes).
- `contour`: edge analysis from [wl-kbptr](https://github.com/moverest/wl-kbptr),
  a few milliseconds with no dependency. Its hints have no text, so search and
  word splitting do not apply. Tune it under [`[hints.contour]`](#contour-options).
- `segment`: splits the screen image into controls, pictures and words, in a
  few milliseconds with no dependency. It puts one hint on each button, field
  or chip, including controls drawn over a photo or a wallpaper. By default
  each word of text gets a hint too. Every link is reachable, and dense text
  gets many hints. Like `contour`, its hints have no text. Choose what it hints
  under [`[hints.segment]`](#segment-options).

Press `/` in hints mode to filter hints by text. See the
[hints search recipe](../guide/recipes.md#search-hints-by-text).

```toml
[hints]
hint_characters = "asdfghjkl"
strategy = "vision"

[hints.ui]
font_size = 12
```

### Hints options

| Option                             | Type         | Default                  | Description                                                                                                                                                |
| ---------------------------------- | ------------ | ------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `enabled`                          | bool         | `true`                   | Turn hints mode on or off                                                                                                                                  |
| `strategy`                         | string       | `"axtree"`               | Element detection: `"axtree"`, `"vision"`, `"contour"` or `"segment"`. Overridable per app                                                                              |
| `capture_scope`                    | string       | `"window"`               | Region `vision`, `contour` and `segment` scan: `"window"` (the screen if nothing is focused) or `"screen"`. Overridable per app and with `neru hints --capture-scope` |
| `hint_characters`                  | string       | `"asdfghjkl"`            | Characters used for labels. Refused if empty, shorter than 2, non-ASCII, or with a repeated character |
| `label_direction`                  | string       | `"normal"`               | `"normal"` or `"reverse"`, see [Choosing a label direction](#choosing-a-label-direction). Overridable per app and with `neru hints --label-direction`      |
| `label_alternation`                | string       | `"none"`                 | `"none"` or `"halves"`, see [Alternating hands](#alternating-hands) |
| `max_depth`                        | int          | `50`                     | Deepest accessibility tree level to read, `0` for unlimited                                                                                                               |
| `include_menubar_hints`            | bool         | `false`                  | Show hints on menubar items                                                                                                                                |
| `include_dock_hints`               | bool         | `false`                  | Show hints on Dock items, and on Mission Control's windows and desktops while `detect_mission_control` is on                                              |
| `include_nc_hints`                 | bool         | `false`                  | Show hints in Notification Center                                                                                                                          |
| `include_stage_manager_hints`      | bool         | `false`                  | Show hints in Stage Manager                                                                                                                                |
| `include_pip_hints`                | bool         | `false`                  | Show hints on Picture in Picture controls                                                                                                                  |
| `include_screen_capture_hints`     | bool         | `false`                  | Show hints on Screen Capture controls                                                                                                                      |
| `detect_mission_control`           | bool         | `false`                  | Detect Mission Control, so hints target its windows and desktops instead of the frontmost window. Refused without `include_dock_hints = true` |
| `additional_menubar_hints_targets` | array        | macOS-specific defaults  | Extra menubar bundle IDs                                                                                                                                   |
| `clickable_roles`                  | array        | shared semantic defaults | Roles that generate hints. See [Clickable roles](#clickable-roles)                                                                                         |
| `ignore_clickable_check`           | bool         | `false`                  | Hint elements of the clickable roles even when the app reports them as disabled. On macOS it also skips the press-action, hidden and hit tests |
| `visible_check_enabled`            | bool         | `false`                  | Enable visibility hit-test (slower but fewer noisy hints)                                                                                                  |
| `select_with`                      | table        | none                     | Steps to run in place of the session's `--action` when a label is finished with modifiers held. See [Select with modifiers](#select-with-modifiers). Overridable per app |

#### Choosing a label direction

`label_direction` sets how multi-character labels are enumerated once
single-character labels run out. With `asdf` and 5 elements:

| Direction          | Sequence         | Notes                                                                              |
| ------------------ | ---------------- | ---------------------------------------------------------------------------------- |
| `normal` (default) | `A S D FA FS`    | Keeps 3 single-char labels, then expands the 4th alphabet slot into 2-char labels. |
| `reverse`          | `AA SA DA FA AS` | Fills the 2-char tier uniformly from the first alphabet character.                 |

Use `normal` for most workflows and for short alphabets. It needs fewer
keystrokes. Use `reverse` when many hints cluster in one region, or when you
often need more than `len(hint_characters)` hints. It spreads first characters
evenly. Set it per app in the [per-app config](#hints-per-app-config) or per
activation with [`neru hints --label-direction`](cli.md#neru-hints).

#### Alternating hands

`label_alternation = "halves"` makes each key of a multi-character label come
from the opposite hand to the key before it. The first half of
`hint_characters` is one hand and the second half the other. For an odd count,
the extra character goes in the first half. So write each hand's characters
together. The default `asdfghjkl` splits into `asdfg` and `hjkl`. The order
within each half still sets which keys are preferred.

Alternation fits fewer labels of each length. With L and R characters in the
two halves and N in all, it applies from N+1 hints up to `L*R*N`, which is 180
for the default. Labels reach three characters after `2*L*R` hints (40).
Without alternation they reach three after `N*N` (81). Above `L*R*N` hints, or with fewer than
four characters, labels are the same as with `"none"`. It works with both label
directions.

### Clickable roles

`hints.clickable_roles` decides which accessibility elements get a hint. Write
entries in Neru's semantic vocabulary, and Neru resolves them to the platform's
AX roles, AT-SPI role names or UI Automation control types.

```toml
[hints]
clickable_roles = ["button", "link", "text_field"]
```

`neru roles` shows the vocabulary and how each name resolves on this machine.
`neru roles --explain` shows how your config resolves.

#### Semantic roles

| Semantic       | macOS (`ax:`)          | Linux (`atspi:`)                        | Windows (`uia:`)      |
| -------------- | ---------------------- | --------------------------------------- | --------------------- |
| `button`       | `AXButton`             | `push button`, `button`, `toggle button` | `Button`, `SplitButton` |
| `menu_button`  | `AXMenuButton`         | `push button menu`                      | —                     |
| `popup_button` | `AXPopUpButton`        | `combo box`                             | `ComboBox`            |
| `combo_box`    | `AXComboBox`           | `combo box`                             | `ComboBox`            |
| `link`         | `AXLink`               | `link`                                  | `Hyperlink`           |
| `checkbox`     | `AXCheckBox`           | `check box`, `check menu item`          | `CheckBox`            |
| `radio`        | `AXRadioButton`        | `radio button`, `radio menu item`       | `RadioButton`         |
| `switch`       | `AXSwitch` †           | `switch`, `toggle button`               | —                     |
| `disclosure`   | `AXDisclosureTriangle` | —                                       | —                     |
| `text_field`   | `AXTextField`          | `entry` ‡, `password text`              | `Edit`                |
| `text_area`    | `AXTextArea`           | `entry` ‡                               | `Edit`                |
| `search_field` | `AXSearchField` †      | `entry` ‡                               | `Edit`                |
| `slider`       | `AXSlider`             | `slider`                                | `Slider`              |
| `stepper`      | `AXIncrementor`        | `spin button`                           | `Spinner`             |
| `tab`          | `AXTabButton` †        | `page tab`                              | `TabItem`             |
| `menu_item`    | `AXMenuItem`           | `menu item`                             | `MenuItem`            |
| `menubar_item` | `AXMenuBarItem`        | —                                       | —                     |
| `dock_item`    | `AXDockItem`           | —                                       | —                     |
| `cell`         | `AXCell`               | `table cell`                            | `DataItem`            |
| `row`          | `AXRow`                | `table row`                             | `TreeItem`            |
| `list_item`    | `AXRow`                | `list item`                             | `ListItem`            |
| `image`        | `AXImage`              | `image`, `icon`                         | `Image`               |
| `static_text`  | `AXStaticText`         | `static`, `label`, `text` ‡             | `Text`                |
| `heading`      | `AXHeading`            | `heading`                               | —                     |
| `color_well`   | `AXColorWell`          | `color chooser`                         | —                     |
| `toolbar_button` | `AXToolbarButton` †  | —                                       | —                     |

A `—` means the platform has no equivalent and the entry is ignored there.
`neru config validate` warns about such an entry once your `clickable_roles`
differs from the shipped list, and always for `additional_clickable_roles`.
`neru roles --explain` and `neru doctor` always report it.

† A subrole. AppKit reports it in the element's subrole while the role stays
generic. For example, a search field is an `AXTextField` with subrole `AXSearchField`.
Neru matches names against both role and subrole, so these work as written.

‡ GTK 3 reports its entries and text views as `text`, which other toolkits use
for read-only text. Neru reads a `text` element as `entry` when AT-SPI marks
it editable, and as `text` otherwise.

#### Native roles

Address any native role directly with its vocabulary prefix:

```toml
clickable_roles = [
    "button",
    "ax:AXDisclosureTriangle",   # macOS only
    "atspi:page tab list",       # Linux only
    "uia:Custom",                # Windows only
]
```

Prefixed entries for another platform are ignored without an error. Many legacy
Win32 and WinForms controls appear only as `uia:Pane`, `uia:Custom` or
`uia:Document` and need naming directly. An unprefixed entry must be a semantic
role, and an unknown one is a config error:

```
hints.clickable_roles: unknown role "AXButton": use "button"
```

### Hints UI

| Option               | Type   | Default    | Description                                                                                                                   |
| -------------------- | ------ | ---------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `font_size`          | int    | `10`       | Font size in points                                                                                                           |
| `font_family`        | string | `""`       | Font family. Accepts [generic aliases](#fonts), and empty means the platform's sans family    |
| `border_radius`      | int    | `-1`       | Corner radius, `-1` for automatic                                                                                                     |
| `padding_x`          | int    | `-1`       | Horizontal padding, `-1` for automatic                                                                                                |
| `padding_y`          | int    | `-1`       | Vertical padding, `-1` for automatic                                                                                                  |
| `border_width`       | int    | `1`        | Border width in pixels                                                                                                        |
| `placement`          | string | `"bottom"` | Label placement relative to the element: `top`, `center`, `bottom`. `top` and `bottom` draw a connector arrow |
| `x_offset`           | int    | `0`        | Moves the label sideways from its placement, in points, positive to the right |
| `y_offset`           | int    | `0`        | Moves the label up or down from its placement, in points, positive downward |
| `background_color`   | color  | derived    | Background color                                                                                                              |
| `text_color`         | color  | derived    | Text color                                                                                                                    |
| `matched_text_color` | color  | derived    | Text color for matched characters                                                                                             |
| `border_color`       | color  | derived    | Border color                                                                                                                  |

Neru measures `placement` from the middle of the element, so a `bottom` label
can cover part of the element's own text. With `y_offset = 4` the label covers
much less of that text, but in a tight list it covers more of the row below.
The offsets move the label and its arrow. The click stays in the middle of the
element. An offset can move a label partly off the screen.

### Boundary highlight

Element outlines for dense layouts, in `[hints.boundary_highlight]`.

| Option             | Type  | Default | Description                    |
| ------------------ | ----- | ------- | ------------------------------ |
| `enabled`          | bool  | `false` | Draw element boundaries        |
| `border_width`     | int   | `1`     | Stroke width in pixels         |
| `border_radius`    | int   | `-1`    | Corner radius, `-1` for an automatic pill |
| `background_color` | color | derived | Element fill color             |
| `border_color`     | color | derived | Element stroke color           |

### Search input UI

`[hints.search_input_ui]` also takes the [hints UI](#hints-ui) options except
`placement` and `matched_text_color`.

| Option     | Type   | Default           | Description                                                                                             |
| ---------- | ------ | ----------------- | ------------------------------------------------------------------------------------------------------- |
| `position` | string | `"bottom_center"` | Anchor: `top_left`, `top_center`, `top_right`, `center`, `bottom_left`, `bottom_center`, `bottom_right` |
| `x_offset` | int    | `0`               | Horizontal offset from anchor                                                                           |
| `y_offset` | int    | `24`              | Vertical offset from anchor                                                                             |
| `width`    | int    | `320`             | Width in pixels                                                                                         |

### Vision

`[hints.vision]` is read only when the global or per-app `strategy` is
`"vision"`. Turning off both `detect_text` and `detect_rectangles` refuses the
file, whatever the strategy.

| Option                             | Type  | Default | Description                                                                   |
| ---------------------------------- | ----- | ------- | ----------------------------------------------------------------------------- |
| `detect_text`                      | bool  | `true`  | Enable text detection                                                         |
| `detect_rectangles`                | bool  | `true`  | Enable rectangle detection                                                    |
| `request_timeout_ms`               | int   | `5000`  | Timeout for one analysis request (one OCR pass), in ms                        |
| `minimum_confidence`               | float | `0.0`   | Minimum confidence (0.0 to 1.0) for keeping an observation                    |
| `merge_iou_threshold`              | float | `0.5`   | Intersection-over-Union overlap at which boxes merge                          |
| `rectangle_max_candidates`         | int   | `100`   | Maximum rectangle candidates to evaluate                                      |
| `rectangle_min_size`               | float | `0.07`  | Minimum rectangle size as a fraction of the captured region's shorter side (`0.07` is 7%) |
| `rectangle_min_aspect`             | float | `0.3`   | Minimum rectangle aspect ratio (width/height)                                 |
| `rectangle_max_aspect`             | float | `10.0`  | Maximum rectangle aspect ratio (width/height)                                 |
| `button_min_confidence`            | float | `0.3`   | Minimum confidence for classifying a rectangle as a button                    |
| `button_min_aspect`                | float | `0.8`   | Minimum aspect ratio for buttons                                              |
| `button_max_aspect`                | float | `8.0`   | Maximum aspect ratio for buttons                                              |
| `button_icon_max_size`             | int   | `48`    | Maximum width/height in pixels for square buttons or icons                    |
| `link_min_aspect`                  | float | `5.0`   | Minimum aspect ratio for text links                                           |
| `link_max_height`                  | int   | `120`   | Maximum height in pixels for text links                                       |
| `link_min_width`                   | int   | `50`    | Minimum width in pixels for text links                                        |
| `image_min_size`                   | int   | `48`    | Minimum width/height in pixels for images                                     |
| `checkbox_max_size`                | int   | `32`    | Maximum width/height in pixels for checkboxes                                 |
| `generic_clickable_min_confidence` | float | `0.5`   | Minimum confidence for generic clickable elements                             |

### Contour options

`[hints.contour]` works on all three platforms. Defaults are wl-kbptr's. Sizes
are logical pixels (points on Retina). Edge thresholds are Sobel gradient
magnitudes on a 0 to 255 grayscale frame, at most 1530. Lower them for faint
outlines on low-contrast themes, and widen the target bounds to hint
notification cards and toasts.

| Option                | Type  | Default | Description                                                                             |
| --------------------- | ----- | ------- | --------------------------------------------------------------------------------------- |
| `request_timeout_ms`  | int   | `2000`  | Time budget for one pass. A pass over budget returns no targets                         |
| `edge_low_threshold`  | int   | `70`    | Canny low threshold, which extends an edge. Must be at most the high value              |
| `edge_high_threshold` | int   | `220`   | Canny high threshold, which starts an edge. Lower finds fainter outlines                |
| `min_target_width`    | float | `7.0`   | Blobs this wide or narrower are noise                                                   |
| `min_target_height`   | float | `3.0`   | Blobs this tall or shorter are noise                                                    |
| `max_target_width`    | float | `650.0` | Blobs this wide or wider are layout containers                                          |
| `max_target_height`   | float | `160.0` | Blobs this tall or taller are layout containers                                         |
| `flat_line_height`    | float | `6.0`   | Nested strokes no taller than this are dropped (hamburger lines, underlines)            |
| `container_height`    | float | `50.0`  | A blob this tall holding button-sized children is a card and is dropped for them        |
| `same_center_slack`   | float | `8.0`   | A nested blob whose center is this close to its parent's duplicates the parent          |
| `square_icon_size`    | float | `40.0`  | A roughly square parent smaller than this keeps its box and drops its inner detail      |
| `square_icon_slack`   | float | `5.0`   | How far from square (width minus height) that parent may be                             |

### Segment options

`[hints.segment]` works on all three platforms.

| Option    | Type   | Default   | Description                                                                                                                                                                                                                        |
| --------- | ------ | --------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `targets` | string | `"words"` | What `segment` hints. `"words"` puts a hint on every word, so every link is reachable. `"phrases"` joins words of one color into phrases, for fewer hints on dense text. `"controls"` hints buttons, fields, icons and pictures, and no text |

```toml
[hints.segment]
targets = "phrases"
```

### Auto-refresh options

Hints label what was on screen when they opened. A page that finishes loading,
a menu that opens or a panel that appears leaves them out of date.
`[hints.auto_refresh]` scans again while hints are open.

These trigger a scan:

- an accessibility change in the focused app
- a switch to another app
- a menu opening or closing
- Mission Control opening or closing
- a scroll Neru performs

On Windows and Linux a switch to another window of the same app counts too.
Rewritten text, such as a ticking clock, does not. On Linux some Qt apps
report less, see [Platform support](platform-support.md#known-gaps).

A scan runs once the app has reported no change for 150 ms, so a run of
changes costs one scan. An app whose UI keeps changing is scanned at most
every 2 seconds.

Web pages often keep drawing after their last notification. So after each
scan Neru checks again up to three times over about a second, and stops at
the first check that finds the page unchanged. After that, Neru misses a
change the app does not report, such as a button Safari adds to a page later.
Run `action refresh_hints` to pick it up.

No scan runs while you type a label or a search. A scan that finds nothing
keeps hints open.

| Option    | Type | Default | Description                                               |
| --------- | ---- | ------- | --------------------------------------------------------- |
| `enabled` | bool | `false` | Scan again while hints are open when the app's UI changes |

```toml
[hints.auto_refresh]
enabled = true
```

### Hints default hotkeys

```toml
[hints.hotkeys]  # plus the shared defaults under Per-mode hotkeys
"/"         = "action search_hints"
"Backspace" = "action backspace"
"Tab"       = "action cycle_hint"
"Shift+Tab" = "action cycle_hint --backward"
```

### Select with modifiers

`[hints.select_with]` lets the key that finishes a label choose what the
selection does. Hold a modifier set while typing that key, and the steps for
that set run in place of the session's `--action`.

```toml
[hints.select_with]
ctrl = ["action session_action", "idle"]   # the session's action, then exit
alt = "action right_click"
cmd = "action left_click --modifier cmd"   # open a link in a new tab
"ctrl+alt" = ["action copy_text", "idle"]  # copy the hint's text, then exit
```

- **Keys** are modifier sets: one or more of `cmd`, `ctrl`, `alt`, `shift` and
  `primary`, joined with `+`, as in `"cmd+shift"`. Aliases such as `command`,
  `control` and `option` work too. A set matches only when exactly those
  modifiers are held.
- **Values** are steps, written as in a hotkey binding, so actions, macros,
  `exec` and mode commands all work. They run after the cursor moves to the
  hint, so a click step acts on it.
- **`action session_action`** runs the session's own `--action` there, with
  its `--modifier`. Use it when an entry should do what the session does and
  then something more, such as exiting a `--repeat` session in one key.
- **Afterwards** the session ends as its `--action` would have. A `--repeat`
  session, or one opened without `--action`, reopens hints. Any other session
  exits and runs its binding's `--on-exit`. A step that leaves the mode ends
  it early. Leaving to idle still runs `--on-exit`. Entering another mode runs
  nothing. Until the steps finish, Neru ignores labels you type, but bindings
  such as `Escape` still work.
- **Hold the modifier for the whole label if you like.** Every hint character
  typed with a set that has an entry goes into the label. Only the key that
  finishes the label picks the entry. A chord whose modifiers have no entry is
  a key binding as usual.
- **Neru refuses a binding for one of those chords at load.** A mapped set
  plus a hint character is label input, so a binding for that chord could
  never run. Rebind the key or drop the character from `hint_characters`. With
  the defaults, `shift` collides with `Shift+L`, since `l` is a hint
  character. Neru checks every hotkey table in force, including global and
  per-app ones.
- **Only a physically held modifier selects an entry.** A sticky modifier
  still means "hold this on the next click", so a label typed with one runs
  the session's action holding it.
- On Linux a held Shift turns a symbol hint character into its shifted
  symbol, so use letters with `shift`.

### Hints per-app config

An empty string or an unset bool keeps the `[hints]` value. How an entry
applies is under [Per-app hotkey overrides](#per-app-hotkey-overrides).

| Field                        | Type   | Description                                                                                  |
| ---------------------------- | ------ | -------------------------------------------------------------------------------------------- |
| `bundle_id`                  | string | App bundle ID                                                                                |
| `strategy`                   | string | `"axtree"`, `"vision"`, `"contour"` or `"segment"`                                           |
| `capture_scope`              | string | `"window"` or `"screen"`                                                                     |
| `label_direction`            | string | `"normal"` or `"reverse"`                                                                    |
| `additional_clickable_roles` | array  | Extra roles to treat as clickable, same vocabulary as [`clickable_roles`](#clickable-roles) |
| `ignore_clickable_check`     | bool   | Hint elements of the clickable roles in this app even when it reports them as disabled. On macOS it also skips the press-action, hidden and hit tests |
| `visible_check_enabled`      | bool   | Enable visibility hit-test for this app                                                      |
| `hotkeys`                    | map    | [per-app hotkey overrides](#per-app-hotkey-overrides)                                        |
| `select_with`                | map    | Entries that replace [`select_with`](#select-with-modifiers) ones for the same modifier set while this app is focused. `"__disabled__"` removes one |

## [grid]

Settings for grid mode. How the mode behaves is in
[`neru grid`](cli.md#neru-grid).

```toml
[grid]
characters = "asdfghjkl"
capture_scope = "window"
```

### Grid options

| Option              | Type   | Default                       | Description                                                                                                       |
| ------------------- | ------ | ----------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `enabled`           | bool   | `true`                        | Turn grid mode on or off                                                                                          |
| `capture_scope`     | string | `"screen"`                    | Region the grid covers: `screen` or `window` (the screen if nothing is focused). `--capture-scope` overrides it   |
| `characters`        | string | `"abcdefghijklmnpqrstuvwxyz"` | Primary grid labels. Cannot be empty or contain non-ASCII                                                        |
| `sublayer_keys`     | string | `"abcdefghijklmnpqrstuvwxyz"` | Subgrid labels, first 9 used (3×3). Empty uses the grid's label characters. Cannot contain non-ASCII             |
| `max_label_length`  | int    | `4`                           | Maximum coarse-grid label length (2 to 4). A lower limit enlarges the coarse grid to still cover the screen      |
| `row_labels`        | string | `""`                          | Custom row labels. Empty infers them from `characters`                                                            |
| `col_labels`        | string | `""`                          | Custom column labels. Empty infers them from `characters`                                                         |
| `live_match_update` | bool   | `true`                        | Highlight cells as you type                                                                                       |
| `hide_unmatched`    | bool   | `true`                        | Hide non-matching cells                                                                                           |
| `prewarm_enabled`   | bool   | `true`                        | Pre-compute grid on startup                                                                                       |
| `enable_gc`         | bool   | `false`                       | Periodic memory cleanup. Needs a daemon restart |

Neru checks the label sets at three levels.

- **Refused.** An empty `characters`, non-ASCII in `characters` or
  `sublayer_keys`, or a `max_label_length` outside 2 to 4.
- **Warned.** `neru config validate` warns, and the file loads, when
  `characters`, `row_labels` or `col_labels` has a single character, a repeat
  (case-folded, so `aA` repeats), whitespace or a control character. It also
  warns when `row_labels` or `col_labels` has non-ASCII.

  The grid then drops each repeat. A `characters` with fewer than two distinct
  characters falls back to `a-z`. Short row or column labels limit the grid to
  the cells they can name. Neru infers an empty `row_labels` or `col_labels`
  from `characters`, so it reports their faults as `characters`.
- **Silent.** `sublayer_keys` gets no warning. The grid drops its repeats, so a
  9-character set with a repeat leaves one subgrid cell unlabeled.

### Grid UI

| Option                     | Type   | Default | Description                                                                                                                |
| -------------------------- | ------ | ------- | -------------------------------------------------------------------------------------------------------------------------- |
| `font_size`                | int    | `10`    | Largest label size in points. Labels shrink, at one size for the whole grid, to fit small cells, and never hide          |
| `font_family`              | string | `""`    | Font family. Accepts [generic aliases](#fonts), and empty means the platform's sans family |
| `border_width`             | int    | `1`     | Border width in pixels                                                                                                     |
| `background_color`         | color  | derived | Cell background                                                                                                            |
| `text_color`               | color  | derived | Label text                                                                                                                 |
| `matched_text_color`       | color  | derived | Typed prefix of a matched cell's label                                                                                    |
| `matched_background_color` | color  | derived | Matched cell background                                                                                                    |
| `matched_border_color`     | color  | derived | Matched cell border                                                                                                        |
| `border_color`             | color  | derived | Default cell border                                                                                                        |

### Grid default hotkeys

```toml
[grid.hotkeys]  # plus the shared defaults under Per-mode hotkeys
"`"         = "toggle-cursor-follow-selection"
"Space"     = "action reset"
"Backspace" = "action backspace"
```

### Grid per-app config

| Field           | Type   | Description                                           |
| --------------- | ------ | ----------------------------------------------------- |
| `bundle_id`     | string | App bundle ID                                         |
| `capture_scope` | string | `screen` or `window` region for this app              |
| `hotkeys`       | map    | [per-app hotkey overrides](#per-app-hotkey-overrides) |

## [recursive_grid]

Settings for recursive grid mode. How the mode behaves is in
[`neru recursive_grid`](cli.md#neru-recursive_grid).

```toml
[recursive_grid]
grid_cols = 2
grid_rows = 2
keys = "uijk"   # one key per cell
```

### Recursive grid options

| Option            | Type   | Default       | Description                                                                                                     |
| ----------------- | ------ | ------------- | --------------------------------------------------------------------------------------------------------------- |
| `enabled`         | bool   | `true`        | Turn the mode on or off                                                                                             |
| `capture_scope`   | string | `"screen"`    | Region the first level covers: `screen` or `window` (the screen if nothing is focused). `--capture-scope` overrides it |
| `grid_cols`       | int    | `3`           | Columns, at least 1. Columns times rows must be at least 2 |
| `grid_rows`       | int    | `3`           | Rows, at least 1. Columns times rows must be at least 2 |
| `keys`            | string | `"rtyfghvbn"` | Cell selection keys, exactly `grid_cols` times `grid_rows` characters |
| `min_size_width`  | int    | `1`           | Minimum cell width, in points (scaled with the display on Windows and X11)                                      |
| `min_size_height` | int    | `1`           | Minimum cell height, in points (scaled with the display on Windows and X11)                                     |
| `max_depth`       | int    | `10`          | Maximum recursion levels, at least 1 |
| `layers`          | array  | `[]`          | Per-depth layout overrides (see below)                                                                          |

#### Layers

Each entry overrides the grid dimensions and keys at one depth. A depth with
no entry uses the top-level `grid_cols`, `grid_rows` and `keys`. An entry must
set all three, under the same rules as the top-level ones, or Neru refuses the
file.

| Field       | Type   | Default  | Description                              |
| ----------- | ------ | -------- | ---------------------------------------- |
| `depth`     | int    | `0`      | Depth to override, counted from 0        |
| `grid_cols` | int    | required | Columns at this depth                    |
| `grid_rows` | int    | required | Rows at this depth                       |
| `keys`      | string | required | Selection keys, one per cell at this depth |

```toml
[recursive_grid]
layers = [
  { depth = 0, grid_cols = 2, grid_rows = 2, keys = "crtn" },
  { depth = 1, grid_cols = 3, grid_rows = 3, keys = "gcrhtnmwv" },
]
```

### Recursive grid animation

| Option        | Type | Default | Description                                                |
| ------------- | ---- | ------- | ---------------------------------------------------------- |
| `enabled`     | bool | `true`  | Native depth transitions on supported platforms            |
| `duration_ms` | int  | `50`    | Transition duration, in ms. 0 draws the next depth at once |

### Recursive grid UI

Labels shrink to fit narrowing cells, keeping each cell at least
`label_autohide_multiplier` times the font size, and hide below
`min_font_size`. All labels in one draw share a size. Set `min_font_size` to
`font_size` to never shrink. The sub-key preview follows the same rule with its
own size and multiplier.

| Option                                | Type   | Default | Description                                                                  |
| ------------------------------------- | ------ | ------- | ---------------------------------------------------------------------------- |
| `font_size`                           | int    | `10`    | Largest label size                                                           |
| `font_family`                         | string | `""`    | Font family. Accepts [generic aliases](#fonts), and empty means the platform's sans family |
| `line_width`                          | int    | `1`     | Grid line width                                                              |
| `line_color`                          | color  | derived | Grid line color                                                              |
| `highlight_color`                     | color  | derived | Selected cell highlight                                                      |
| `text_color`                          | color  | derived | Label text                                                                   |
| `label_background`                    | bool   | `false` | Background behind labels                                                     |
| `label_background_color`              | color  | derived | Label background                                                             |
| `label_background_padding_x`          | int    | `-1`    | Horizontal label padding, `-1` for automatic                                         |
| `label_background_padding_y`          | int    | `-1`    | Vertical label padding, `-1` for automatic                                           |
| `label_background_border_radius`      | int    | `-1`    | Label corner radius, `-1` for automatic                                              |
| `label_background_border_width`       | int    | `1`     | Label border width                                                           |
| `label_char`                          | string | `""`    | Override all cell labels with a single character, such as `·`. Empty uses the key |
| `min_font_size`                       | int    | `6`     | Smallest size a label or the sub-key preview shrinks to before it hides      |
| `label_autohide_multiplier`           | float  | `1.5`   | Shrink the label so each cell stays at least the font size times this, `0` turns it off      |
| `sub_key_preview`                     | bool   | `false` | Show a mini-grid of the next level's keys inside each cell                   |
| `sub_key_preview_font_size`           | int    | `8`     | Sub-key preview font size                                                    |
| `sub_key_preview_autohide_multiplier` | float  | `1.5`   | The same requirement for the preview, measured against one sub-cell          |
| `sub_key_preview_text_color`          | color  | derived | Sub-key preview text color                                                   |
| `sub_key_preview_label_char`          | string | `""`    | Override sub-key labels with a single character, such as `·`. Empty uses the key  |

### Recursive grid default hotkeys

```toml
[recursive_grid.hotkeys]  # plus the shared defaults under Per-mode hotkeys
"`"         = "toggle-cursor-follow-selection"
"Space"     = "action reset"
"Backspace" = "action backspace"
```

### Recursive grid per-app config

`[[recursive_grid.app_configs]]` takes `bundle_id`, `capture_scope` and
[`hotkeys`](#per-app-hotkey-overrides), as in [grid](#grid).

## [bisect]

Settings for bisect mode. How the mode behaves is in
[`neru bisect`](cli.md#neru-bisect).

```toml
[bisect]
capture_scope = "window"
```

### Bisect options

| Option          | Type   | Default    | Description                                                                                                        |
| --------------- | ------ | ---------- | ------------------------------------------------------------------------------------------------------------------ |
| `enabled`       | bool   | `true`     | Turn the mode on or off                                                                                                |
| `capture_scope` | string | `"screen"` | Region the session starts from: `screen` or `window` (the screen if nothing is focused). `--capture-scope` overrides it |

### Bisect default hotkeys

The quadrant cells show whichever single-character keys are bound to the
quadrant cuts.

```toml
[bisect.hotkeys]  # plus the shared defaults under Per-mode hotkeys
"`"         = "toggle-cursor-follow-selection"
"h"         = "action bisect --direction=left"
"j"         = "action bisect --direction=down"
"k"         = "action bisect --direction=up"
"l"         = "action bisect --direction=right"
"y"         = "action bisect --direction=up_left"
"u"         = "action bisect --direction=up_right"
"b"         = "action bisect --direction=down_left"
"n"         = "action bisect --direction=down_right"
"Space"     = "action reset"
"Backspace" = "action backspace"
```

### Bisect animation

| Option        | Type | Default | Description                                              |
| ------------- | ---- | ------- | -------------------------------------------------------- |
| `enabled`     | bool | `true`  | Native transition between cuts on supported platforms    |
| `duration_ms` | int  | `50`    | Transition duration, in ms. 0 draws the next cut at once |

### Bisect UI

The same options and defaults as [`[recursive_grid.ui]`](#recursive-grid-ui). `label_char`
overrides the four quadrant labels, and `label_autohide_multiplier` and
`min_font_size` shrink and then hide them. The `sub_key_preview*` options are
accepted and do nothing.

### Bisect per-app config

`[[bisect.app_configs]]` takes `bundle_id`, `capture_scope` and
[`hotkeys`](#per-app-hotkey-overrides), as in [grid](#grid).

## [vim]

Settings for vim mode. How the mode behaves is in
[`neru vim`](cli.md#neru-vim).

```toml
[vim]
capture_scope = "screen"

[vim.ui]
cursor_color = "#FF8800AA"

[vim.keymaps.normal]
"<Space>j" = "<Plug>(jump)"

[vim.hotkeys]
"Ctrl+c" = "idle"
```

### Vim options

| Option          | Type   | Default    | Description                                                                                         |
| --------------- | ------ | ---------- | --------------------------------------------------------------------------------------------------- |
| `enabled`       | bool   | `true`     | Turn the mode on or off                                                                             |
| `capture_scope` | string | `"window"` | What is read: `window` (the screen if nothing is focused) or `screen`. `--capture-scope` overrides it |

### Vim UI

| Option                    | Type   | Default | Description                                                                                                  |
| ------------------------- | ------ | ------- | ------------------------------------------------------------------------------------------------------------ |
| `font_size`               | int    | `13`    | Status bar and notice font size                                                                              |
| `font_family`             | string | `""`    | Status bar and notice font. Accepts [generic aliases](#fonts), and empty means a monospaced face             |
| `cursor_color`            | color  | derived | Bar down the cursor's left edge. The cursor's fill is this color at about a third of its alpha. Also the fill of the cursor's character in the lens |
| `selection_color`         | color  | derived | Fill of the visual selection                                                                                 |
| `match_color`             | color  | derived | Underline of each search match, and outline of the one under the cursor                                      |
| `container_color`         | color  | derived | Outline of the container the cursor is in, and at a third of its opacity of the block around it. A fully transparent color hides both |
| `status_background_color` | color  | derived | Background of the status bar                                                                                 |
| `status_text_color`       | color  | derived | Text of the status bar, and of the mode chip while vim waits on input                                        |

Vim draws jump labels and the lens as hint badges, in the font, colors,
border and padding of [`[hints.ui]`](#hints). The waiting notice uses the
hint badge's colors, border and corners, in the font above.

The status bar's mode chip is `theme.accent` in normal mode and
`theme.accent_alt` in visual mode, with text in `theme.on_accent_alt`. While
vim waits on a command, a jump, a motion or typing, the chip is an outline in
the hint border color.

### Vim keymaps

`[vim.keymaps.normal]` and `[vim.keymaps.visual]` map keys to other keys
inside vim, the way vim's `nnoremap` and `xnoremap` do. Both sides are in
vim's notation, such as `"<Space>j"`, `"<C-j>"` or `"<CR>"`, and letter case
counts, so `H` and `h` are different keys. Both tables ship empty.

```toml
[vim.keymaps.normal]
"H" = "^"
"L" = "$"
"<Space>j" = "<Plug>(jump)"
"s" = "<Nop>"
"S" = "<Plug>(read-screen)<Plug>(jump)"

[vim.keymaps.visual]
"H" = "^"
```

- The keys a mapping runs are vim's built-in keys and are not mapped again.
  So mapping `"<Space>j" = "s"` runs vim's built-in `s`, which changes a
  character. Write vim mode's commands as `<Plug>(name)`, with the names in
  the table below.
- One mapping can run several commands, in order, as `S` above reads the
  screen and then starts a jump. One key runs at most eight of them.
- `"<Nop>"` makes the keys do nothing.
- A key that starts a longer mapping waits one second for the rest of it,
  then runs as typed.
- Your mapping of a key replaces vim mode's default mapping of it, listed in
  the table below. A default key you map to something else no longer runs its
  command.
- Mappings apply in normal and visual mode. Vim mode does not map keys typed
  on the `:` line, after an operator such as `d`, after `f` or `r`, during an
  `s` jump, or into the app after `i`.
- `"<Esc>" = "<Nop>"` in `[vim.keymaps.normal]` stops `Escape` from leaving
  vim mode. It still cancels what is pending, and `:q` leaves.
- Neru refuses any other mapping of `Escape`. It also refuses:
  - keys it does not read, such as `<Del>` and `<S-Left>`
  - a name vim does not know, such as `<M-j>`
  - a `<Plug>` name vim mode does not have
  - two spellings of one sequence, such as `"<Space>j"` and `"<space>j"`

  Write `<lt>` for a literal `<`. A refused mapping refuses the whole file, as
  any invalid option does.
- `[vim.hotkeys]` runs first. A key bound there never reaches these tables.

| Command                     | Mapped by default to | Does                                                              |
| --------------------------- | -------------------- | ----------------------------------------------------------------- |
| `<Plug>(jump)`              | `s`                  | Start a jump                                                      |
| `<Plug>(read-screen)`       | `<C-l>`              | Read the screen again                                             |
| `<Plug>(left-click)`        | `<CR>`, `gc`         | Click at the cursor. A count clicks that many times, up to three |
| `<Plug>(right-click)`       | `gr`                 | Right click at the cursor, with a count as above                 |
| `<Plug>(middle-click)`      | `gm`                 | Middle click at the cursor, with a count as above                |
| `<Plug>(move-mouse)`        | `gh`                 | Move the real cursor to the vim cursor                            |
| `<Plug>(scroll-line-down)`  | `<C-e>`              | Scroll the app down two lines                                     |
| `<Plug>(scroll-line-up)`    | `<C-y>`              | Scroll the app up two lines                                       |
| `<Plug>(scroll-half-down)`  | `<C-d>`              | Scroll the app down half the region read                          |
| `<Plug>(scroll-half-up)`    | `<C-u>`              | Scroll the app up half the region read                            |
| `<Plug>(scroll-page-down)`  | `<C-f>`              | Scroll the app down most of the region read                       |
| `<Plug>(scroll-page-up)`    | `<C-b>`              | Scroll the app up most of the region read                         |
| `<Plug>(scroll-left)`       | `zh`                 | Scroll the app left eight characters, or the count                |
| `<Plug>(scroll-right)`      | `zl`                 | Scroll the app right eight characters, or the count               |
| `<Plug>(scroll-half-left)`  | `zH`                 | Scroll the app left half the width read                           |
| `<Plug>(scroll-half-right)` | `zL`                 | Scroll the app right half the width read                          |
| `<Plug>(center-line)`       | `zz`                 | Scroll the app until the cursor's line is in the middle. `zz` runs vim's own `zz` first, so a count picks the line |
| `<Plug>(next-icon)`         | `]i`                 | Move to the next icon                                             |
| `<Plug>(prev-icon)`         | `[i`                 | Move to the previous icon                                         |

Visual mode maps `<CR>` to `gs`, the drag operator.

### Vim hotkeys

`[vim.hotkeys]` ships empty, because vim mode uses every key. A key you bind
there runs its action, and vim does not see it. Binding `"Escape"` means
Escape no longer leaves visual mode either. To keep that and stop Escape from
leaving vim mode, map it to `<Nop>` in [`[vim.keymaps.normal]`](#vim-keymaps).

A two-letter sequence such as `"jk"` takes its first key as the start of the
sequence, so `j` alone would no longer move. While vim types into the app, the
keys bound here type as they would without vim. Otherwise the table follows
[per-mode hotkeys](#per-mode-hotkeys).

### Vim per-app config

`[[vim.app_configs]]` takes `bundle_id`, `capture_scope` and
[`hotkeys`](#per-app-hotkey-overrides), as in [grid](#grid).

## [scroll]

Keyboard-driven scrolling.

```toml
[scroll]
scroll_step = 80
invert_scroll = true
```

### Scroll options

| Option             | Type | Default   | Description                                                                       |
| ------------------ | ---- | --------- | --------------------------------------------------------------------------------- |
| `scroll_step`      | int  | `50`      | Pixels per line scroll action                                                     |
| `scroll_step_half` | int  | `500`     | Pixels per half-page action                                                       |
| `scroll_step_full` | int  | `1000000` | Pixels for top/bottom jump actions                                                |
| `invert_scroll`    | bool | `false`   | Invert scroll direction (for tools like Mos that reverse synthetic scroll events) |

### Scroll default hotkeys

```toml
[scroll.hotkeys]  # plus the shared defaults under Per-mode hotkeys
"k"       = "action scroll_up"
"j"       = "action scroll_down"
"h"       = "action scroll_left"
"l"       = "action scroll_right"
"gg"      = "action go_top"
"Shift+G" = "action go_bottom"
"u"       = "action page_up"
"PageUp"  = "action page_up"
"d"       = "action page_down"
"PageDown"= "action page_down"
```

### Scroll per-app config

| Field              | Type   | Description                                           |
| ------------------ | ------ | ----------------------------------------------------- |
| `bundle_id`        | string | App bundle ID                                         |
| `scroll_step`      | int    | `scroll_step` for this app                            |
| `scroll_step_half` | int    | `scroll_step_half` for this app                       |
| `scroll_step_full` | int    | `scroll_step_full` for this app                       |
| `hotkeys`          | map    | [per-app hotkey overrides](#per-app-hotkey-overrides) |

## [monitor_select]

Picks a display by typing the label on its badge. Monitors are ordered top to
bottom, then left to right.

```toml
[monitor_select]
enabled = true
characters = "asdf"
```

| Option       | Type   | Default       | Description                        |
| ------------ | ------ | ------------- | ---------------------------------- |
| `enabled`    | bool   | `false`       | Enable interactive monitor picking |
| `characters` | string | `"123456789"` | Characters used for monitor labels |

### Monitor select UI

| Option                 | Type   | Default | Description                                                                                  |
| ---------------------- | ------ | ------- | -------------------------------------------------------------------------------------------- |
| `font_size`            | int    | `96`    | Largest badge label size. It shrinks to fit the badge, which is capped at 80% of the monitor |
| `font_family`          | string | `""`    | Badge label font family. Accepts [generic aliases](#fonts), and empty means sans             |
| `subtitle_font_size`   | int    | `18`    | Largest monitor name size. It shrinks so a long name fits the badge                          |
| `subtitle_font_family` | string | `""`    | Subtitle font family. Accepts [generic aliases](#fonts), and empty uses the label's          |
| `border_radius`        | int    | `-1`    | Badge corner radius, `-1` for automatic                                                      |
| `padding_x`            | int    | `-1`    | Horizontal padding, `-1` for automatic                                                       |
| `padding_y`            | int    | `-1`    | Vertical padding, `-1` for automatic                                                         |
| `border_width`         | int    | `1`     | Badge border width                                                                           |
| `background_color`     | color  | derived | Badge fill color                                                                             |
| `text_color`           | color  | derived | Label text color                                                                             |
| `matched_text_color`   | color  | derived | Partially-typed label text color                                                             |
| `border_color`         | color  | derived | Badge border color                                                                           |
| `backdrop_color`       | color  | derived | Per-monitor overlay backdrop tint, black at 20% opacity in light and 40% in dark             |
| `subtitle_text_color`  | color  | derived | Subtitle text color                                                                          |

### Monitor select default hotkeys

`monitor_select` does not ship the shared defaults under
[Per-mode hotkeys](#per-mode-hotkeys), only this one:

```toml
[monitor_select.hotkeys]
"Escape" = "idle"
```

## [virtual_pointer]

Styles the pointer character Neru draws in place of the cursor. The standalone
overlay, drawn when `hide_cursor` hides the system cursor, is macOS-only. The
in-frame indicator in grid and recursive-grid overlays uses the same options on
every platform.

```toml
[virtual_pointer.ui]
char = "+"
font_size = 12
```

### Virtual pointer UI

| Option        | Type   | Default | Description                                                                                                                |
| ------------- | ------ | ------- | -------------------------------------------------------------------------------------------------------------------------- |
| `char`        | string | `"●"`   | Character to display                                                                                                       |
| `font_size`   | int    | `8`     | Font size in points                                                                                                        |
| `font_family` | string | `""`    | Font family. Accepts [generic aliases](#fonts), and empty means the platform's sans family |
| `text_color`  | color  | derived | Character color                                                                                                            |

## [mouse_action_indicator]

A transient marker drawn where a mouse action happens. Works on all platforms,
and animation timing may differ slightly between them.

```toml
[mouse_action_indicator]
enabled = true
actions = ["left_click", "right_click"]

[mouse_action_indicator.ui]
shape = "square"
```

| Option    | Type     | Default                                        | Description        |
| --------- | -------- | ---------------------------------------------- | ------------------ |
| `enabled` | bool     | `false`                                        | Enable indicators  |
| `actions` | string[] | every click, press, release, and toggle action | Triggering actions |

`actions` accepts any mouse button action from the
[action names](cli.md#action-names) that a mode `--action` accepts.

### Mouse action indicator UI

| Option             | Type   | Default    | Description          |
| ------------------ | ------ | ---------- | -------------------- |
| `size`             | int    | `36`       | Diameter in points   |
| `border_width`     | int    | `2`        | Border width         |
| `background_color` | color  | derived    | Fill color           |
| `border_color`     | color  | derived    | Stroke color         |
| `shape`            | string | `"circle"` | `circle` or `square` |

### Mouse action indicator animation

| Option          | Type   | Default      | Description                                    |
| --------------- | ------ | ------------ | ---------------------------------------------- |
| `duration_ms`   | int    | `260`        | Animation duration, in ms                       |
| `start_scale`   | float  | `0.55`       | Starting scale                                 |
| `end_scale`     | float  | `1.35`       | Ending scale                                   |
| `start_opacity` | float  | `0.85`       | Starting opacity                               |
| `end_opacity`   | float  | `0.0`        | Ending opacity                                 |
| `easing`        | string | `"ease_out"` | `linear`, `ease_in`, `ease_out`, `ease_in_out` |

On macOS, the indicator fades without scaling while Reduce Motion is on in
System Settings.

## [mode_indicator]

A floating label that follows the cursor and shows the current mode.

```toml
[mode_indicator.hints]
enabled = true
text = "H"
```

### Per-mode

Each mode has a `[mode_indicator.<mode>]` table for `scroll`, `hints`, `grid`,
`recursive_grid`, `bisect`, `monitor_select` and `vim`. Only `scroll` is shown by
default, and the default `text` is the mode's name in title case, such as
`Recursive Grid`.

| Option             | Type   | Default        | Description                       |
| ------------------ | ------ | -------------- | --------------------------------- |
| `enabled`          | bool   | varies by mode | Show the indicator for this mode |
| `text`             | string | varies by mode | Label text                        |
| `background_color` | color  | derived        | Override background color         |
| `text_color`       | color  | derived        | Override text color               |
| `border_color`     | color  | derived        | Override border color             |

### Mode indicator UI

| Option               | Type   | Default | Description                                                                                                                |
| -------------------- | ------ | ------- | -------------------------------------------------------------------------------------------------------------------------- |
| `font_size`          | int    | `10`    | Font size                                                                                                                  |
| `font_family`        | string | `""`    | Font family. Accepts [generic aliases](#fonts), and empty means the platform's sans family |
| `background_color`   | color  | derived | Background with alpha                                                                                                      |
| `text_color`         | color  | derived | Text color                                                                                                                 |
| `border_color`       | color  | derived | Border color                                                                                                               |
| `border_width`       | int    | `1`     | Border width                                                                                                               |
| `padding_x`          | int    | `-1`    | Horizontal padding, `-1` for automatic                                                                                             |
| `padding_y`          | int    | `-1`    | Vertical padding, `-1` for automatic                                                                                               |
| `border_radius`      | int    | `-1`    | Corner radius, `-1` for automatic                                                                                                  |
| `indicator_x_offset` | int    | `20`    | X offset from cursor, positive to the right                                                                                    |
| `indicator_y_offset` | int    | `20`    | Y offset from cursor, positive downward                                                                                     |

The badge is centered on the cursor plus these offsets and kept on the cursor's screen.

## [sticky_modifiers]

Tap a modifier inside a mode to hold it for the following actions.

```toml
[sticky_modifiers]
tap_max_duration = 200
```

| Option             | Type | Default | Description                                         |
| ------------------ | ---- | ------- | --------------------------------------------------- |
| `enabled`          | bool | `true`  | Enable sticky modifiers                             |
| `tap_max_duration` | int  | `300`   | Longest press that counts as a tap, in ms. `0` always toggles |

### Sticky modifiers UI

`[sticky_modifiers.ui]` takes the same options and defaults as
[`[mode_indicator.ui]`](#mode-indicator-ui), except `indicator_x_offset` defaults
to `-40` (left of the cursor).

On Linux the indicator draws `❖⇧⌥⌃`. If they show as boxes, set `font_family`
to a font with those glyphs.

## [smooth_cursor]

Animates cursor movement. Off by default.

```toml
[smooth_cursor]
move_mouse_enabled = true
max_duration = 150
```

| Option                       | Type  | Default | Description                                    |
| ---------------------------- | ----- | ------- | ---------------------------------------------- |
| `move_mouse_enabled`         | bool  | `false` | Enable animated mouse movement                 |
| `steps`                      | int   | `10`    | Number of animation steps                      |
| `max_duration`               | int   | `200`   | Longest animation, in ms                   |
| `duration_per_pixel`         | float | `0.1`   | Ms per point for jumps, giving constant speed  |
| `relative_movement_duration` | int   | `50`    | Fixed duration per relative move, in ms, at least 10 |

`relative_movement_duration` applies to `move_mouse_relative`, which the
default arrow bindings use. Each relative move takes this fixed time, so cursor
speed scales with the step size. A move arriving mid-animation extends the
current endpoint, so no distance is lost under key repeat or
[`held_repeat` acceleration](#held_repeat).

## [smooth_scroll]

Splits each scroll into chunked ease-out events. How fine a step can be
depends on the platform, see [Platform support](platform-support.md#notes).

```toml
[smooth_scroll]
enabled = true
```

| Option               | Type  | Default | Description                        |
| -------------------- | ----- | ------- | ---------------------------------- |
| `enabled`            | bool  | `false` | Enable smooth scrolling            |
| `steps`              | int   | `20`    | Number of animation steps          |
| `max_duration`       | int   | `180`   | Longest animation, in ms       |
| `duration_per_pixel` | float | `1.0`   | Ms per pixel for adaptive duration |

- On Hyprland, enabling it sends a continuous delta instead of wheel notches,
  which some apps scale differently. Trim `scroll.scroll_step` if the distance
  changes.
- Under [`[held_repeat]`](#held_repeat), each repeat folds in what the previous
  animation had not yet sent, so N repeats travel as far as N presses (within a
  wheel notch per repeat on X11).
- A scroll with a different modifier set cancels the animation in flight and
  drops its remaining distance.

## [held_repeat]

Repeats scroll, page, `move_cell` and `snap` actions while the key is held, and
glides the cursor for a held `move_mouse_relative` (see [Glide](#glide)).

A held `snap --direction` moves from element to element, one scan per repeat,
so a repeat waits for the scan before it. A repeat of a binding whose previous
run has not finished is dropped. A sequence slower than `interval_ms` sets the
cadence, and repeats do not queue up behind it.

```toml
[held_repeat]
enabled = true
accel_enabled = true
```

| Option                 | Type     | Default                   | Description                                             |
| ---------------------- | -------- | ------------------------- | ------------------------------------------------------- |
| `enabled`              | bool     | `false`                   | Master toggle for held-key repeat and the glide         |
| `initial_delay_ms`     | int      | `50`                      | Delay before the first repeat, in ms                      |
| `interval_ms`          | int      | `50`                      | Interval between repeats, in ms                           |
| `accel_enabled`        | bool     | `false`                   | Ramp the glide's speed up the longer the key stays held |
| `accel_ramp_ms`        | int      | `500`                     | Hold time to reach `accel_max_multiplier`, in ms          |
| `accel_max_multiplier` | float    | `4.0`                     | Speed multiplier at full ramp                           |
| `accel_targets`        | string[] | `["move_mouse_relative"]` | Action names eligible for acceleration                  |

### Glide

A held key bound to a lone `move_mouse_relative` glides the cursor along its
`--dx`/`--dy` instead of repeating, at the same angle its taps move. Speed is
the length of the binding's step per `interval_ms`. So 10 points every 50ms
is 200 points a second, and `--dx 30 --dy 40` steps 50 points.

The glide runs from key down to release, so `initial_delay_ms` does not apply.
It eases up to speed from rest in about 120ms, and stops where you release the
key. A tap moves one step.

Two held keys move diagonally at the same speed. Opposite keys cancel, and the
larger step sets the speed. Pressing or releasing a second key curves the path
over the same 120ms. The glide works across monitors, and a click during it
acts at the cursor's current position.

### Acceleration

With `accel_enabled = true`, the glide speed ramps linearly to
`accel_max_multiplier` times the binding's speed over `accel_ramp_ms`. With the
defaults a 10px binding reaches about 500px/s at 250ms and 800px/s from about
500ms.

- `accel_targets` accepts only `move_mouse_relative`. Any other entry, or an
  empty list while `accel_enabled = true`, is a config error.
- `accel_enabled = true` with `enabled = false` does nothing, and
  `neru config validate` warns.

## [systray]

The system tray icon and its menu.

```toml
[systray]
enabled = false
```

| Option    | Type | Default | Description                |
| --------- | ---- | ------- | -------------------------- |
| `enabled` | bool | `true`  | Show the tray icon |

A change to `enabled` needs a daemon restart, since `neru config reload` keeps
the icon as is. On Windows, notifications need the tray, see
[Platform support](platform-support.md#notes).

## [logging]

Neru always logs to the console. Set `disable_file_logging = false` to also
write a JSON log file. Its path is under
[Log File Locations](../guide/troubleshooting.md#log-file-locations).

```toml
[logging]
log_level = "debug"
disable_file_logging = false
```

| Option                 | Type   | Default  | Description                                                                 |
| ---------------------- | ------ | -------- | --------------------------------------------------------------------------- |
| `log_level`            | string | `"info"` | Level: `debug`, `info`, `warn`, `error`                                     |
| `disable_file_logging` | bool   | `true`   | Log to the console only. Set `false` to also write a JSON log file          |
| `log_file`             | string | `""`     | Log file path when file logging is on. Empty uses the platform default path |
| `max_file_size`        | int    | `10`     | MB before the log file is rotated                                           |
| `max_backups`          | int    | `5`      | Rotated log files to keep                                                   |
| `max_age`              | int    | `30`     | Days to keep rotated log files                                              |

A change to any `[logging]` option needs a daemon restart, since
`neru config reload` keeps the logger as is.

`info` covers daemon start (with the config path) and stop, config reloads,
and mode activation and exit. `warn` marks something Neru worked around, and
`error` a failure it could not recover from. Use `debug` temporarily for key
routing, hint generation, overlays or IPC. No level logs typed text, fed keys,
exec output or config values.
