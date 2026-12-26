# The Wayland keyboard is a proxy

**Status**: accepted

On Wayland, Neru now holds every physical keyboard (`EVIOCGRAB`) for the
daemon's lifetime. It re-emits everything it reads through one uinput keyboard
of its own, `neru-keyboard-proxy`. The compositor's libinput reads that device
and nothing else.

Capturing keys for a mode is then a routing decision on the one goroutine that
reads the devices. It is no longer a grab that has to be acquired on every
activation. That is the same shape as the macOS `CGEventTap`, which is
installed once and enabled with a flag.

The grab it replaces was acquired per mode, and it could not be acquired
instantly. Grabbing a device while a key is held sends that key's release only
to the grabber. libinput never sees it, keeps the key down, and swallows its
next press (#1087). For the modifier of an activation chord, that meant a
stuck Super in every application the user touched next.

So the tap waited for the chord to be physically released before it grabbed.
It polled `EVIOCGKEY` every five milliseconds. While it waited, every key the
user typed went to the focused application. If the base key was held longer
than the modifier, it kept waiting, up to half a second more. During that time
the overlay held exclusive keyboard focus and dropped what it received.

It also rebuilt its xkb state from a fresh Wayland connection on every
activation, which took four roundtrips and a keymap compile. And it ran a
second reader of the same devices beside the passive global-hotkey listener.
That listener then had to reconcile its view of the keyboard every time a mode
had come and gone (`waylandEvdevGrabGeneration`,
`resyncModifiersFromKernel`).

The mode appeared at once, but it accepted input between a hundred and six
hundred milliseconds later. "Latency is the product" is the first property in
the root guide, and this was the Linux path's largest cost.

With the proxy there is no such window, because there is nothing to wait for.
The whole design rests on one invariant. The forward rule
(`eventtap/linux/evdev_forward.go`) is that invariant and nothing else. **A
release is re-emitted exactly when its press was.** A press is re-emitted
whenever no mode is capturing, and withheld otherwise. Its repeats and its
release follow it wherever it went.

So a mode that opens under its activation chord costs nothing. The chord's
presses reached the compositor, so its releases do too. The compositor's view
of the keyboard is never wrong in either direction. Everything the old design
used to repair that view is deleted, not rewritten: the pre-grab waits,
`initialKeys`, the synthetic releases injected at shutdown, and the passive
listener's reconciliation.

The invariant covers presses the proxy saw, so the proxy has to exist before
the first one. It is built when the daemon starts, not by the first mode. A
device is never held with a key down.

A keyboard can be found with a key down under a fresh grab. For example, a
daemon or a remapper launched from a compositor binding, with the binding's
modifier still held. That keyboard is released again at once, and grabbed
once it is idle, polled ten milliseconds apart. That wait is paid once per
device, never per activation.

It replaces the first version's seeds. Those pushed a key found held as an
already-forwarded press, so its release would be re-emitted. That was the
second rejected option below in another form. Libinput drops a release for a
key it never saw pressed on the proxy, so the modifier stays down on the
physical device. Hyprland merges modifier state across every keyboard, so on
Hyprland every key typed afterwards carried Super. It first showed up for a
kanata user on Hyprland with no `[hotkeys]`. There, nothing built the proxy
until a mode did, under the binding that launched it.

The proxy gives three more things the tap could not.

- A matched hotkey chord is withheld, so the focused application never sees
  the activation chord. Every other platform's hotkey mechanism already does
  this.
- Modifier passthrough becomes "re-emit this press after all". The held
  modifiers go out with it and belong to the compositor until they are
  physically released. There is no re-tap per auto-repeat and nothing to undo
  when the mode ends.
- A mode never sees the activation chord's modifier, since the session counts
  only presses made after it began. So a hint label typed while Super is still
  coming up is read as the label.

Modifiers themselves are never withheld, in a mode or out of one. The
compositor's view of them is always the physical one. A compositor bind on a
bare modifier keeps firing while a mode is open (#1665). The other platforms
already do this. The macOS tap returns every flags-changed event, and the
Windows hook forwards every modifier.

Sticky modifiers are the exception. With them on, a lone modifier tap in a
mode is Neru's sticky toggle, not the compositor's shortcut, so the proxy
masks it as below. That undoes #1666 while sticky modifiers are on. A bare
modifier bind no longer fires inside a mode, and the Linux guide says so. The
Windows hook masks a lone Alt or Win tap the same way (#2175).

Withholding has one side effect the tap never had, because the tap left the
chord's key with the compositor. A modifier pressed and released with nothing
in between is a shortcut of its own. KWin and Mutter open the launcher on it,
and a Hyprland release bind fires on it. Each decides "nothing in between" by
whether another key went down under the modifier. Neru keeps that key, so with
`Super+;` bound, the launcher opened on every activation.

So the proxy taps `KEY_F15` in place of any non-modifier press it withholds
under a held modifier (`cancelModifierShortcut`), whether a chord's key or a
mode's. It is a key pressed under the modifier, which is all the compositor
checks for.

`KEY_UNKNOWN` filled that role first, because it has no keysym and so
nothing can bind it. Hyprland reads a key with no keysym from a virtual
keyboard as a wheel event, since its `CKeybindManager` marks scroll input
with keysym 0 (seen in 0.56.2). With `SUPER + mouse_down` bound, every
`Super+;` activation switched workspaces one by one down to the last.

`KEY_F15` arrives as `XF86Launch6` in the default xkb keymap, which no desktop
binds by default. The cost is that it is a real key. A bind on the held
modifier plus F15 fires once per activation, and a tool that ignores
modifiers sees a short F15 tap. Neru does not pick the key per compositor,
because a missed Hyprland detection would bring the workspace switching back
silently.

A tap on a key the user holds would release it early. So while F15 is down
the proxy taps F14 (`XF86Launch5`), and while both are down it taps F16
(`XF86Launch7`). With all three down it taps nothing.

With sticky modifiers on, the proxy also taps it before a modifier release
that Neru reads as a sticky toggle. Every modifier release Neru sends through
libei gets the same tap. The wlroots virtual keyboard sets modifier state
without key events, so it needs none.

## Considered options

- **Keep the on-demand grab and tune the waits.** Sharing one reader between
  the listener and the tap removes the xkb rebuild and the ioctl polls. Waking
  on the release event instead of a timer removes the five-millisecond
  quantum. Dropping the second wait removes the overlay grab.

  None of it removes the wait itself. That wait is the user's own
  chord-release time, fifty to two hundred milliseconds on every activation,
  and keys typed during it go to the wrong window. The wait is inherent to
  acquiring a grab under a held key, so this path cannot match macOS.
- **Grab immediately and send the releases of pre-held keys synthetically.**
  That repairs the compositor's view, but libinput's per-device state cannot
  be reached from userspace. It still has the chord's modifier down on the
  physical device and swallows its next press. For a compositor binding such
  as Super+Enter after a mode, that delivers a bare Enter to the focused
  application. Rejected for that failure alone.
- **The proxy, opt-in behind a config option.** An option would let a user
  keep the old behaviour. But every option is a cost, and the root guide says
  to pay it only when no single default is right for everyone. There is no
  such user. The old path was slower, lost keys, and could still leave a
  modifier stuck when its time limits ran out. What the proxy changes for the
  compositor (one virtual keyboard in place of the physical ones) is
  documented instead.

## Consequences

- Wayland keyboard capture needs a writable `/dev/uinput`. That is the same
  udev rule that scroll injection and `neru key` already need. Without it the
  proxy reads passively. Hotkeys still match, the chord also reaches the
  application, and a mode falls back to the overlay's keyboard focus as
  before. Without readable `/dev/input` there is no proxy at all, also as
  before.
- The compositor sees `neru-keyboard-proxy` while the daemon runs. Per-device
  compositor settings apply to it, and the physical keyboards go quiet. LED
  state the compositor sets on the proxy is copied back to the physical
  devices.
- A key remapper (kanata, keyd) that holds its input keyboards refuses Neru's
  grab and is left alone. Its virtual output keyboard is captured instead,
  because it carries the user's keys.
- A remapper can start while the daemon holds the keyboards: launched later,
  restarted, or started by systemd at the same moment. It then finds them
  held. Kanata treats the failed grab as a warning and runs with no input
  until a node is created under `/dev/input`.

  So Neru watches for a remapper's output device to appear. That is a uinput
  keyboard from another process. sysfs files it directly under
  `devices/virtual/input` (`isVirtualInputNode`, checked by
  `TestIsVirtualInputNode`). When one appears, Neru yields every physical
  keyboard the capture holds (`yieldPhysicalKeyboards`).

  Each keyboard is ungrabbed and revoked (`EVIOCREVOKE`) once no key on it is
  down, so a forwarded press is never separated from its release. The revoke
  wakes its reader with ENODEV. It leaves the fd dead, not reusable, until the
  reader closes it.

  Kanata grabs its inputs two seconds after creating its output device (its
  startup delay). So three seconds after yielding, the capture adopts whatever
  is still free again, which is any keyboard the remapper did not want. The
  initial scan runs the same yield when it finds such a device, in case a
  remapper is still inside its delay. Keyd and `kanata --nodelay` grab the
  moment they start, before their output device can be seen, so they get the
  keyboards first.

  Any uinput keyboard from another process looks like a remapper's output. One
  that is not (a key injector, a controller mapper) costs the same three
  seconds once. During that time keys reach the compositor unremapped and
  hotkeys are silent.

  A mode never pays that cost. A keyboard is not released while a session is
  capturing keys. The release and a session's start both happen under the
  device lock, so neither can slip past the other. A session requested while
  a keyboard is yielded is refused (`TestEvdevProxy_StartSessionYielded`). The
  mode then falls back to the overlay's keyboard focus, as it does while a key
  is held.
- A keyboard can reconnect while a remapper keeps running, for example through
  a KVM switch. The remapper's output device never goes away, so the yield
  above does not run. Neru and the remapper then both try to grab the new node.
  Kanata does not retry a refused grab until another node appears.

  So while Neru captures a remapper's output, it yields a new physical keyboard
  for the same three seconds before it tries to grab it (`yieldNewKeyboard`,
  checked by `TestEvdevProxy_NewKeyboard`). For a keyboard the remapper does not
  want, Neru hotkeys do not work for three seconds after each plug-in.

  A keyboard can also appear while a mode is open. Its keys would reach the
  focused application. So the mode uses the overlay's keyboard focus until it
  ends (`TestEvdevProxy_NewKeyboardInSession`).

  A remapper can restart during that wait. Neru then yields the keyboard again
  and starts a new three second wait. Only the last wait on a keyboard ends in a
  grab.
- A remapper that exits releases its input keyboards the moment its output
  device disappears. The released keyboards are existing nodes, so no inotify
  event announces them. So when a captured device vanishes, Neru rescans
  `/dev/input`, which adopts them. When the remapper's output device comes back,
  the yield above hands them over again. After a quick restart the rescan can
  find the new output device first, so it runs the same yield. A physical
  keyboard that vanishes while a remapper runs starts no rescan, because the
  scan could grab a keyboard the remapper is about to take.
- A captured device that vanishes with a key down never reports its release.
  The kernel queues one as it unregisters the device. But a read made after
  the device is gone fails before returning it, and a reader frozen across a
  suspend makes that read. The key then stays down on the proxy keyboard, and
  the compositor reads every later key as a chord with it.

  So each reader tracks the keys its device has down. When the device
  vanishes, it sends their releases and a SYN_REPORT through the proxy before
  the rescan (`releaseHeld`, checked by `TestEvdevProxy_KeyboardGone` and,
  against a real kernel, `TestWaylandEvdevCapture_KeyboardGone`).
- A remapper's device auto-detect takes any node that advertises keyboard
  keys. Kanata's excludes only a device named `kanata`, and keyd's only its own
  virtual keyboard. So either one grabs `neru-keyboard-proxy` when the daemon
  creates it, or when the remapper starts if the daemon is already up. With the
  remapper's output grabbed here, that is a loop. Every key circles between
  the two processes and reaches the compositor from neither.

  Neru cannot change the remapper's filter. So the proxy probes its own nodes
  every half second from the run goroutine. The probe is a grab and ungrab
  that no key can fall inside, because that goroutine is the device's only
  writer. It fails open when another process holds one (`probeOwnDevices`,
  checked by `TestEvdevProxy_ProbeOwnDevices`). The probe against a real
  kernel is `TestProxyNode_HeldByAnother`. The remapper's output goes back to
  the compositor, so the user's keys and remaps work. What is lost is
  capturing keys for a mode.

  Failing open is the one time the proxy releases a keyboard without waiting
  for it to be idle. So a key that is down at that moment, whose press the
  proxy re-emitted, is first released on the proxy keyboard
  (`releaseForwarded`, checked by `TestEvdevProxy_FailOpenReleasesKeys`). Its
  physical release goes to the physical device, whose libinput never saw the
  press and drops it. A key left down on the proxy would stay down for the
  daemon's lifetime. On Hyprland that was a Super merged into every key typed
  afterwards. The setup guide tells remapper users to exclude the `neru-`
  devices instead.
- A remapper's output keyboard also advertises relative motion and mouse
  buttons, so a key can move the pointer. So does a receiver that exposes a
  mouse and a keyboard on one node. Grabbing such a device takes its motion,
  so Neru gives the motion somewhere to go.

  A second uinput device, `neru-pointer-proxy`, is created the first time such
  a keyboard is grabbed, and never otherwise. It carries every relative axis
  and the mouse buttons. Buttons are not keys to the forward rule, the matcher
  or a mode. They and the motion bypass all three (`isPointerButton`).

  A button outside the mouse range is dropped, not advertised. A joystick or
  gamepad button on the pointer proxy would make udev classify it as a
  joystick (`isMouseButton`). The proxy keyboard itself stays a pure keyboard
  for the same reason.
- A device that reports position axes (a keyboard with a built-in trackpad on
  the same node) is never grabbed. Re-emitting touches would need its axis
  ranges and slots. So its keys stay out of Neru's reach, as X11's grab
  already leaves them. Only ABS_X, ABS_Y and the multitouch position axes
  count (`hasPointerAxes`). A Bluetooth keyboard's volume knob is an absolute
  axis too, and turning such keyboards away left them uncaptured.
- Every keystroke on the system passes through the daemon while it runs. The
  run goroutine takes no lock the mode handler can hold. If the daemon
  crashes, the kernel recovers by dropping every grab and the uinput device
  with the process. A daemon that hangs instead of crashing holds the
  keyboards. keyd's users accept the same risk. It is why the run goroutine
  must stay as lean as the macOS tap callback.
