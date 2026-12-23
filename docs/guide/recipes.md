# Recipes

Ready-to-copy configs for common goals. Add one to your `config.toml`, then
run `neru config reload`. The launcher keys are examples, so change them to
suit you.

## Clicking

### Click as soon as a hint is typed

Click as soon as you finish typing a hint label:

```toml
[hotkeys]
"Primary+Shift+Space" = "hints --action left_click"
"Primary+Shift+R"     = "hints --action right_click"   # context menu
```

A `[hotkeys]` entry that opens a mode replaces that mode's default launcher,
listed under [Global hotkeys](../reference/configuration.md#global-hotkeys).
It does not add a second one. So plain `hints` is gone even with only the
second line. To keep it, bind it again, such as
`"Primary+Shift+H" = "hints"`.

### Click with Return

Click the selected hint with `Return`:

```toml
[hints.hotkeys]
"Enter"         = "action left_click"
"Shift+Enter"   = "action right_click"
"Primary+Enter" = "action middle_click"
"Ctrl+Enter"    = "action left_click,left_click"   # double-click
```

A comma chain clicks several times at one point, so
`"action left_click,left_click,left_click"` triple-clicks. See
[`neru action left_click`](../reference/cli.md#neru-action-left_click-right_click-middle_click).

### Click and leave the mode with one key

Click and leave hints mode with one key. The same lines work in the other
mode tables, such as `[grid.hotkeys]`:

```toml
[hints.hotkeys]
"Shift+L" = ["action left_click", "idle"]
"Shift+R" = ["action right_click", "idle"]
```

The mode exits even if the click fails. To stay in the mode on failure, write
`"action left_click --bail-on-error"`. See
[Failure policy](../reference/cli.md#failure-policy).

### Pause after a click

Hold the pointer still after a click, for apps such as Discord that need it:

```toml
[recursive_grid.hotkeys]
# Click, wait, then reset, which moves the cursor back to the grid center
"Ctrl+J" = ["action left_click", "action sleep 0.05", "action reset"]
```

### Drag with any mouse button

Press a button, navigate, and release it elsewhere. Middle-drag pans the
canvas in apps such as Blender, and right-drag creates shortcuts on Windows.

```toml
[recursive_grid.hotkeys]
"Shift+I" = "action left_click --state down"    # shipped default
"Shift+U" = "action left_click --state up"      # shipped default
"Shift+O" = "action right_click --state down"
"Shift+P" = "action right_click --state up"
"Shift+K" = "action middle_click --state down"
"Shift+J" = "action middle_click --state up"
```

For one key that presses and then releases, use
`"Shift+I" = "action left_click --toggle"`. `Escape` mid-drag releases the
button.

To start a drag from a hint:

```toml
[hotkeys]
"Primary+Shift+D" = "hints --action left_mouse_down"
```

### Add a shortcut for a button an app lacks

Give a button its own key, such as `Cmd+1` for the Home view in Claude for
macOS. A root-level `[[app_configs]]` entry applies only while that app has
focus.

**If the button has unique text,** filter hints to it and click the first
match with the `neru-click` script from
[Scripting](scripting.md#select-an-element-by-its-label). This survives window
moves and resizes:

```toml
[[app_configs]]
bundle_id = "com.anthropic.claudefordesktop"
hotkeys = { "Cmd+1" = "exec ~/.local/bin/neru-click --role button --text Home" }
```

The script asks `neru query hints` for the label, because Neru assigns new
labels on each scan. See
[`neru query`](../reference/cli.md#neru-query). A common word can match other
buttons too, such as "Code" matching every "Copy code" button.

**Otherwise, click at an offset from the window's top-left corner.** This
survives window moves, but not layout changes. Define the steps once as a
[macro](../reference/configuration.md#macros), then bind each button by its
offset:

```toml
[macros]
window_click = [
    "action move_mouse --window --x -1000 --y -1000",   # clamps to the top-left corner
    "action sleep 0.1",
    "action move_mouse_relative --dx $1 --dy $2",
    "action sleep 0.1",
    "action left_click",
]

[[app_configs]]
bundle_id = "com.anthropic.claudefordesktop"
hotkeys = {
    "Cmd+1" = "macro window_click 100 70",
    "Cmd+2" = "macro window_click 250 70",
    "Cmd+3" = "macro window_click 400 70"
}
```

Get each offset by subtracting the window's top-left corner from the button's
screen position. For a window that never moves, `action move_mouse --x 113 --y 123`
with absolute coordinates also works.

## Hints

### Search hints by text

Filter hints by element text. Press `/` (`action search_hints`) in hints mode,
or open hints with search showing:

```toml
[hotkeys]
"Primary+Shift+Space" = "hints --search"
```

- Typing filters by element title, description or value. `Space` is allowed.
  Type text in another script by its romanization, so `shenzhen` finds 深圳
  and `boris` finds Борис.
- The initials of words match too. Each letter matches the start of the next
  word or the letter right after the one before it, so `sas` finds "Save As", `orf`
  finds "openRecentFile" and `sz` finds 深圳.
- `Return` and `Tab` take the best match first. That is a full-title match, then
  a title that starts with the text, then a word that does, then initials,
  and last a match inside a word.
- A label typed after a space narrows the matches to that label. `save a`
  keeps the `save` matches whose label starts with `A`, along with any text
  still matching `save a`. Once one is left, `Return` acts on it.

  With `--confirm-on-label`, it acts as soon as one is left, without
  `Return`. A single match by text alone still waits for `Return`. To turn
  this on only for searches opened with `/`, bind
  `"/" = "action search_hints --confirm-on-label"` under `[hints.hotkeys]`.
- `Backspace` deletes a character. `Escape` cancels and restores all hints.
- `Tab` (`action cycle_hint`) moves between matches without running the action.

`Return` closes the search. What else it does depends on the matches:

| Matches | With `--action`                                   | Without `--action`                      |
| ------- | ------------------------------------------------- | --------------------------------------- |
| None    | Every hint comes back                             | Every hint comes back                   |
| One     | Moves the cursor to it and runs the action        | Moves the cursor to it                  |
| Several | The matches keep their labels, so type one        | Moves the cursor to the best match      |

Search needs element text, so it does not work with the `contour` or `segment`
strategy.

### Wait for a page to load before hints redraw

Wait for the page to update after a click before hints redraw, in one app only:

```toml
[[hints.app_configs]]
bundle_id = "com.brave.Browser"
hotkeys = {
	"Return" = ["action left_click", "action sleep 0.8", "hints"],
	"Shift+L" = "__disabled__"
}
```

These keys merge over `[hints.hotkeys]` for Brave only. Other modes'
`app_configs` work the same way.

### Find a missing role and add it

An app may report something you can click under a role that
[`clickable_roles`](../reference/configuration.md#clickable-roles) leaves out,
such as an image or plain text. Find that role, then add it for that app only.

1. Try the likely roles. `--role` applies to one run and changes no config.
   Switch to the app during the sleep:

   ```bash
   sleep 3; neru hints --role image
   ```

   Try `static_text` and `heading` too. `neru roles` lists the rest.

2. If none of them hints the element, look its role up in the accessibility
   tree. On macOS, use one of
   [these inspectors](#inspect-an-apps-accessibility-tree-macos). On Linux, use
   Accerciser. On Windows, use Accessibility Insights. Write a role that
   `neru roles` does not list with its
   [prefix](../reference/configuration.md#native-roles), as in
   `ax:AXDateTimeArea`.

3. Get the app's `bundle_id`. Switch to the app during the sleep again:

   ```bash
   sleep 3; neru query app
   ```

4. Add the role for that app. Neru refuses two `[[hints.app_configs]]` entries
   for one app, so if you already have one, add the role there. Finder, for
   example, reports the files in icon view as images:

   ```toml
   [[hints.app_configs]]
   bundle_id = "com.apple.finder"
   additional_clickable_roles = ["image"]
   ```

5. Run `neru config reload` and show hints in the app again.

Avoid adding `static_text` or `image` to the global `clickable_roles`. Most
apps use them for things you cannot click, and each one would get a label.

If the role is right and the element still has no hint, try
`ignore_clickable_check = true` in the same entry. If the element is not in the
accessibility tree at all, no role can reach it. Use a
[hint strategy](../reference/configuration.md#hints) that reads the screen, such
as `segment`.

### Inspect an app's accessibility tree (macOS)

Find an element's role and text for `clickable_roles` or `--role` with one of:

- **UIElementInspector**, an Apple sample app that needs no Xcode:
  [UIElementInspector.zip](https://developer.apple.com/library/mac/samplecode/UIElementInspector/UIElementInspector.zip)
- **Accessibility Inspector**: **Xcode > Open Developer Tool > Accessibility
  Inspector**

`neru roles` maps Neru's role names to the platform's.

## Cursor

### Put the cursor back after a click

Return the cursor to where it was after hints clicks:

```toml
[hotkeys]
"Primary+Shift+Space" = ["action save_cursor_pos", "hints"]

[hints.hotkeys]
"Enter" = ["action left_click", "idle", "action restore_cursor_pos"]
```

When the click comes from the mode's `--action`, use the repeatable
`--on-exit` flag:

```toml
[hotkeys]
"Primary+Shift+Space" = [
    "action save_cursor_pos",
    "hints --action left_click --on-exit 'action restore_cursor_pos'",
]
```

`--on-exit` runs only after the action, so `Escape` leaves the cursor where you
moved it. Use `--slot` to keep two saved positions apart. See
[Cursor slots](../reference/cli.md#cursor-slots).

### Keep the cursor still while you aim

Keep the pointer still while you refine a selection, for menus that close when
the pointer leaves:

```toml
[hotkeys]
"Primary+Shift+G" = "grid --cursor-selection-mode hold"
"Primary+Shift+C" = "recursive_grid --cursor-selection-mode hold"

[recursive_grid.hotkeys]
"Return" = "action left_click"
```

Click and scroll actions act on the selection, and move the pointer only then.
Add `--bare` to act at the real cursor. The default `` ` `` binding,
`toggle-cursor-follow-selection`, switches between `hold` and `follow`.

### Open recursive grid already zoomed in

Open recursive grid already drilled down at the cursor:

```toml
[hotkeys]
"Primary+Shift+2" = "recursive_grid --zoom-to-depth 2"
"Primary+Shift+3" = "recursive_grid --zoom-to-depth 3 --action left_click"
```

A depth beyond the deepest level stops at that level.

## Snapping

[`neru action snap`](../reference/cli.md#neru-action-snap) moves the cursor
onto the nearest element hints would label, without drawing labels. After a
grid gets you close, one snap moves onto a small target without zooming
further.

### Land a grid selection on the element

Zoom with recursive grid, then snap to the element inside the cell, and click
it with a second key:

```toml
[recursive_grid.hotkeys]
"Tab"       = "action snap"
"Shift+Tab" = ["action snap", "action left_click"]
```

Snap searches only the region you zoomed into and leaves the mode open, so
`Shift+L` still clicks afterwards.

The same lines work in `[grid.hotkeys]` once a full label picks a cell, with
or without the subgrid. They also work in `[bisect.hotkeys]` after a cut.

When snap finds nothing, `Shift+Tab` still clicks at the grid's selection. To
skip the click in that case, write `"action snap --bail-on-error"`.

### Walk from element to element

Step through a toolbar or a list with four keys, and keep walking while one is
held:

```toml
[hotkeys]
"Primary+Alt+Shift+H" = "action snap --direction left"
"Primary+Alt+Shift+J" = "action snap --direction down"
"Primary+Alt+Shift+K" = "action snap --direction up"
"Primary+Alt+Shift+L" = "action snap --direction right"

[held_repeat]
enabled = true
```

A step keeps to the same row or column before it jumps to a nearer element
beside it. It never stops on the container around the current element. Avoid
`Primary+Alt+H` on macOS, where `Cmd+Option+H` hides all other apps.

### Jump to the nearest input

Put the cursor in the nearest text field, or on the nearest button named Save:

```toml
[hotkeys]
"Primary+Alt+Shift+I" = ["action snap --role text_field", "action left_click"]
"Primary+Alt+Shift+S" = "action snap --text Save"
```

`--role` and `--text` take the values hints mode does. Quote a term with a
space, as in `--text 'Save As'`.

## Modes and hotkeys

### Toggle a mode with one key

Enter and leave a mode with one key:

```toml
[hotkeys]
"Ctrl+F" = "grid --toggle"
"Ctrl+G" = "recursive_grid --toggle"
"Ctrl+H" = "hints --toggle"
```

### Cycle through modes with one key

Step through hints, recursive grid, grid, bisect and scroll with one key.
Inside a mode, its `[<mode>.hotkeys]` binding wins over the global one, so
every mode in the cycle needs an entry. See
[Resolution order](../concepts/bindings.md#which-binding-wins).

```toml
[hotkeys]
"Primary+Ctrl+F" = "hints"            # from idle

[hints.hotkeys]
"Primary+Ctrl+F" = "recursive_grid"

[recursive_grid.hotkeys]
"Primary+Ctrl+F" = "grid"

[grid.hotkeys]
"Primary+Ctrl+F" = "bisect"

[bisect.hotkeys]
"Primary+Ctrl+F" = "scroll"

[scroll.hotkeys]
"Primary+Ctrl+F" = "hints"            # wrap back to the start
```

`Escape` still returns to idle. The `[hotkeys]` line replaces the default
hints launcher. The other modes keep theirs, listed under
[Global hotkeys](../reference/configuration.md#global-hotkeys), and setting one
to `"__disabled__"` removes it.

### Switch grid layouts with one key

Swap recursive grid layouts. `--no-reload` defers the reload to the last step:

```toml
[hotkeys]
"Cmd+8" = [
    "config set recursive_grid.grid_cols 3 --no-reload",
    "config set recursive_grid.grid_rows 3 --no-reload",
    "config set recursive_grid.keys gcrhtnmwv",
]
"Cmd+9" = [
    "config reset recursive_grid.grid_cols --no-reload",
    "config reset recursive_grid.grid_rows --no-reload",
    "config reset recursive_grid.keys",
]
```

`config set` values persist in the override file. See
[Configuring Neru](configuring.md#how-the-layers-combine).

### Open vim mode straight into a jump

Open vim mode with the jump already waiting for text, by feeding it `s`
once it is open:

```toml
[hotkeys]
"Primary+Shift+V" = ["vim", "action feed --mode s"]
```

### Read the screen again before each jump

By default the jump searches the text read when vim mode opened. Have `s`
read the screen first, so the jump searches the current page:

```toml
[vim.keymaps.normal]
"s" = "<Plug>(read-screen)<Plug>(jump)"
```

See [vim keymaps](../reference/configuration.md#vim-keymaps) for the other
commands a mapping can run.

### Leave global hotkeys to another tool

Leave global bindings to an external daemon such as skhd. An empty `[hotkeys]`
table clears all default global hotkeys:

```toml
[hotkeys]
```

Each `[<mode>.hotkeys]` stays. Trigger modes with `neru hints`, `neru grid` and
so on, as in [Scripting](scripting.md).

## Config files

### Launch the macOS app with another config

Start the macOS app with a specific config, such as a screen-sharing profile.
`~` is not expanded, so use an absolute path:

```bash
open -a neru --args launch -c /absolute/path/to/your/config
```

### Open the config the daemon is using

Open the config the daemon uses:

```bash
neru status --json | jq -r .config | xargs nvim
```

For a new window, pass the pipeline to your terminal, such as
`open -na Ghostty --args -e bash -c "..."` on macOS.
