//
//  keytiming.h
//  Neru
//
//  Copyright © 2026 Neru. All rights reserved.
//

#ifndef KEYTIMING_H
#define KEYTIMING_H

#import <CoreGraphics/CoreGraphics.h>
#import <stdbool.h>
#import <stdint.h>

/// Where a key was on its way to the screen, on the CLOCK_UPTIME_RAW clock in
/// nanoseconds, which is also the clock of a CGEvent's timestamp.
typedef struct {
	uint64_t eventNs;  ///< When the system stamped the key event
	uint64_t entryNs;  ///< When Neru's tap callback started on it
} NeruKeyStamp;

/// Turn key timing on or off. Off, every hook below returns after one atomic
/// read. Go turns it on when the debug log level is.
void NeruSetKeyTimingEnabled(bool enabled);

/// Note the event the mode tap's callback is handling. Only a key down is
/// timed, so anything else clears the stamp. Main thread, at the top of the
/// callback.
void NeruKeyTimingNoteEvent(CGEventType type, CGEventRef event);

/// Note a hotkey press. The first frame with content after the overlay window
/// comes up is reported as its activation. Main thread, from the hotkey tap.
void NeruKeyTimingNoteHotkey(CGEventRef event);

/// Note that the overlay window came up. Main thread.
void NeruKeyTimingOverlayShown(void);

/// The stamp of the event the running tap callback noted. Main thread, from Go
/// code the callback calls.
NeruKeyStamp NeruKeyTimingTake(void);

/// Now, on the stamps' clock.
uint64_t NeruKeyTimingNow(void);

/// Report a key in a mode that Go has finished handling, from any thread. The
/// report waits for the frame the key asked for, or goes out at once when it
/// asked for none.
void NeruKeyTimingHandled(uint64_t eventNs, uint64_t entryNs, uint64_t queuedNs, uint64_t handledNs);

/// Note that the overlay asked for a frame. Main thread.
void NeruKeyTimingRenderRequested(void);

/// Note that the overlay built a frame, and whether it has content. The frame
/// counts as done once Core Animation commits it, which paints its layers.
/// Main thread.
void NeruKeyTimingFrameRendered(bool hasContent);

#endif /* KEYTIMING_H */
