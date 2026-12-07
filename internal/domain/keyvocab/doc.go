// Package keyvocab is the key and modifier vocabulary shared by the event
// taps, the config validators and the mode handler. It has named keys and
// aliases, canonical modifier spellings, the comparison form a keystroke is
// matched in, and the synthetic "__keyup_"/"__modifier_" wire events.
//
// A named key is added here and nowhere else (ADR 0008). An architecture test
// checks that the native emitters that can't import it (the Wayland C overlay
// and the macOS event tap) use the same prefixes.
package keyvocab
