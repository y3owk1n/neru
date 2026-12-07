# Darwin bridge — native-boundary contracts

Read `../AGENTS.md` first (slots, stubs, coordinates). This file covers the ObjC/cgo boundary. `docs/contributing/objective-c.md` is the full memory and threading guide.

- **ARC is on** (`-fobjc-arc`), so `retain`/`release` are compile errors. Use `__bridge_retained` to hand ownership out, `CFBridgingRelease` to take it back and plain `__bridge` to borrow.
- **AX ownership.** Every `AXUIElementRef` handed to Go is +1 retained and owned by Go. `Element.Release()` balances it exactly once. Borrow-only functions must not touch the refcount (rule in `accessibility.h`).
- The leak test is in a different package: `TestTreeWalk_NoLeak` (`internal/adapter/accessibility`, tagged `integration && darwin`). Run it after touching `accessibility*.m`.
- **C to Go callbacks use one of two idioms.**
  - *Registered inside the bridge.* One long-lived handler per subsystem, held in a `cgoSlot[T]` (`cgo_slot.go`), never in a raw package var. The `//export`ed function finds the process-global slot. The slot is generation-counted, so calls to a cleared or replaced handler are dropped. It stays unexported. It has no per-operation ID to hand C, so it cannot serve the other case.
  - *An async dispatch calling back into another package.* `overlayutil`'s callback registry gives each in-flight operation its own ID and generation. They live in a context that `CallbackIDToPointer` / `FreeCallbackContext` allocate and free on the C heap, because Go's GC cannot see native retention. The registry also times the operation out, because the callback may never arrive.
- **Invalidate Mach ports before releasing them.** `CFRelease` alone leaks the kernel port (#1150, `eventtap_darwin.m`).
- **Go-created threads have no autorelease pool.** Wrap traversal and drawing loops in `@autoreleasepool`.
- **Tests in this package need the main-loop harness.** `TestMain` calls `RunMainLoopForTesting(m.Run)` with a `runtime.LockOSThread()` `init`. Without it, dispatched work deadlocks or times out (`runloop.go`).
- **Native code logs through `NeruLog`** (`nativelog.h`), never `NSLog`. `NeruLog` goes to the daemon's logger, levels and log file. `NSLog` writes to a system log Neru does not control. The Go privacy rules apply. Values go in the `detail` argument, not the message.
- **Naming.** C entry points are `Neru*` PascalCase, with one header and `_darwin.m` pair per subsystem. The untagged `doc.go` lets `go vet` resolve the package off macOS, so leave it untagged.
