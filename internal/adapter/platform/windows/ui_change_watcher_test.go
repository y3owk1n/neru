//go:build windows

package windows

import (
	"testing"
	"time"
)

const (
	objidClient            = -4
	roleSystemPushButton   = 0x2B
	roleUnreadable         = -1
	testUIChangeChildIndex = 7
)

func clientEvent(event uint32) uiEvent {
	return uiEvent{event: event, object: objidClient, child: testUIChangeChildIndex}
}

func TestUIChangeClassifier_Observe(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		role   int32
		events []uiEvent
		want   bool
	}{
		{
			name:   "a rewritten text node is no change",
			role:   roleSystemStaticText,
			events: []uiEvent{clientEvent(eventObjectHide), clientEvent(eventObjectShow)},
			want:   false,
		},
		{
			name:   "a text node shown just before its old node hides is no change",
			role:   roleSystemStaticText,
			events: []uiEvent{clientEvent(eventObjectShow), clientEvent(eventObjectHide)},
			want:   false,
		},
		{
			name:   "an object hidden and destroyed counts once against a text show",
			role:   roleSystemStaticText,
			events: []uiEvent{clientEvent(eventObjectHide), clientEvent(eventObjectDestroy), clientEvent(eventObjectShow)},
			want:   false,
		},
		{
			name:   "a shown button is a change",
			role:   roleSystemPushButton,
			events: []uiEvent{clientEvent(eventObjectShow)},
			want:   true,
		},
		{
			name:   "a shown object that cannot be read is a change",
			role:   roleUnreadable,
			events: []uiEvent{clientEvent(eventObjectShow)},
			want:   true,
		},
		{
			name:   "a hidden element no text show balances is a change",
			role:   roleSystemStaticText,
			events: []uiEvent{clientEvent(eventObjectHide), clientEvent(eventObjectDestroy)},
			want:   true,
		},
		{
			name: "two elements hidden against one text show is a change",
			role: roleSystemStaticText,
			events: []uiEvent{
				clientEvent(eventObjectHide),
				{event: eventObjectHide, object: objidClient, child: testUIChangeChildIndex + 1},
				clientEvent(eventObjectShow),
			},
			want: true,
		},
		{
			name:   "a window shown is a change",
			role:   roleSystemStaticText,
			events: []uiEvent{{event: eventObjectShow, object: objidWindow}},
			want:   true,
		},
		{
			name:   "a menu opening is a change",
			role:   roleSystemStaticText,
			events: []uiEvent{{event: eventSystemMenuStart, object: objidWindow}},
			want:   true,
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			classifier := uiChangeClassifier{role: func(uiEvent) int32 { return scenario.role }}
			now := time.Now()

			changed, awaiting := false, false

			for _, event := range scenario.events {
				switch classifier.observe(event, now) {
				case uiVerdictChange:
					changed = true
				case uiVerdictAwaitBalance:
					awaiting = true
				case uiVerdictNone:
				}
			}

			if awaiting && classifier.balanceDue() {
				changed = true
			}

			if changed != scenario.want {
				t.Fatalf("change reported = %v, want %v", changed, scenario.want)
			}
		})
	}
}

func TestUIChangeClassifier_ObserveQuiet(t *testing.T) {
	lookups := 0
	classifier := uiChangeClassifier{role: func(uiEvent) int32 {
		lookups++

		return roleSystemPushButton
	}}
	now := time.Now()

	classifier.reported(now)

	if got := classifier.observe(
		clientEvent(eventObjectShow),
		now.Add(uiChangeQuiet/2),
	); got != uiVerdictNone {
		t.Fatalf("a show during the quiet period = %v, want none", got)
	}

	if lookups != 0 {
		t.Fatalf("the quiet period looked up %d roles, want 0", lookups)
	}

	if got := classifier.observe(
		clientEvent(eventObjectShow),
		now.Add(uiChangeQuiet),
	); got != uiVerdictChange {
		t.Fatalf("a show after the quiet period = %v, want a change", got)
	}
}

func TestUIChangeClassifier_ObserveOldText(t *testing.T) {
	classifier := uiChangeClassifier{role: func(uiEvent) int32 { return roleSystemStaticText }}
	now := time.Now()

	for range 5 {
		classifier.observe(clientEvent(eventObjectShow), now)
	}

	if got := classifier.observe(
		clientEvent(eventObjectHide),
		now.Add(time.Second),
	); got != uiVerdictAwaitBalance {
		t.Fatalf("a hide = %v, want a wait for its balance", got)
	}

	if !classifier.balanceDue() {
		t.Fatal("a removal after old text shows reported no change")
	}
}

func TestUIChangeClassifier_ObserveTextOnce(t *testing.T) {
	classifier := uiChangeClassifier{role: func(uiEvent) int32 { return roleSystemStaticText }}
	now := time.Now()

	classifier.observe(clientEvent(eventObjectHide), now)
	classifier.observe(clientEvent(eventObjectShow), now.Add(40*time.Millisecond))

	if classifier.balanceDue() {
		t.Fatal("a rewritten text node reported a change")
	}

	removed := uiEvent{
		event:  eventObjectHide,
		object: objidClient,
		child:  testUIChangeChildIndex + 1,
	}

	if got := classifier.observe(
		removed,
		now.Add(60*time.Millisecond),
	); got != uiVerdictAwaitBalance {
		t.Fatalf("a hide = %v, want a wait for its balance", got)
	}

	if !classifier.balanceDue() {
		t.Fatal("a removal right after a rewrite reported no change")
	}
}
