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

/// Timestamps for one key, in CLOCK_UPTIME_RAW nanoseconds (the CGEvent
/// timestamp clock).
typedef struct {
	uint64_t eventNs;  ///< When the system stamped the key event
	uint64_t entryNs;  ///< When Neru's tap callback started on it
} NeruKeyStamp;

/// Turn key timing on or off. When off, every hook below returns after one
/// atomic read. Go turns it on at debug log level.
void NeruSetKeyTimingEnabled(bool enabled);

/// Note the event the mode tap callback is handling. Only key down is timed,
/// anything else clears the stamp. Main thread, top of the callback.
void NeruKeyTimingNoteEvent(CGEventType type, CGEventRef event);

/// Note a hotkey press. The first frame with content after the overlay shows
/// is reported as its activation. Main thread, from the hotkey tap.
void NeruKeyTimingNoteHotkey(CGEventRef event);

/// Note that the overlay window came up. Main thread.
void NeruKeyTimingOverlayShown(void);

/// The stamp of the event the running tap callback noted. Main thread, from Go
/// code the callback calls.
NeruKeyStamp NeruKeyTimingTake(void);

/// Now, on the stamps' clock.
uint64_t NeruKeyTimingNow(void);

/// Report a key Go finished handling. Any thread. Waits for the frame the key
/// requested, or reports at once if it requested none.
void NeruKeyTimingHandled(uint64_t eventNs, uint64_t entryNs, uint64_t queuedNs, uint64_t handledNs);

/// Note that the overlay asked for a frame. Main thread.
void NeruKeyTimingRenderRequested(void);

/// Note that the overlay built a frame, and whether it has content. The frame
/// counts as done once Core Animation commits it. Main thread.
void NeruKeyTimingFrameRendered(bool hasContent);

#endif /* KEYTIMING_H */
