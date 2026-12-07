// Package event names Neru's lifecycle events and delivers them to
// subscribers on a bus.
//
// Name is the only spelling of an event. Hook keys and wire fields derive
// from it (ADR 0008).
//
// Events carry mode, action, slot and display names, bundle IDs, coordinates,
// enums and booleans only. Never UI text, app display names, or typed keys.
// Sticky modifiers are state the user set, so they're allowed. Events are
// logged and leave the process, so the logging rule applies.
package event
