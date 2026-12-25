//go:build linux

package linux

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Tokens the fakes pass around. Opaque to the policy. Tests check which was
// presented and which was kept.
const (
	storedToken  = "stored-token"
	revokedToken = "revoked-token"
	nextToken    = "next-token"
	freshToken   = "fresh-token"
)

// Scripted portal failures. Static so the no-retry test can check the caller
// gets the second attempt's exact error.
var (
	errNotRestorable = errors.New("session could not be restored")
	errPortalRefused = errors.New("portal refused")
	errStoreReadOnly = errors.New("read-only state directory")
)

// fakeTokenStore is a restoreTokenStore that records what the policy did.
type fakeTokenStore struct {
	token   string
	saved   []string
	cleared int
	saveErr error
}

func (f *fakeTokenStore) load() string { return f.token }

func (f *fakeTokenStore) save(token string) error {
	if f.saveErr != nil {
		return f.saveErr
	}

	f.token = token
	f.saved = append(f.saved, token)

	return nil
}

func (f *fakeTokenStore) clear() error {
	f.token = ""
	f.cleared++

	return nil
}

// recordingOpener replays scripted portal replies and records the token each
// attempt presented. An extra attempt past the script fails loudly.
type recordingOpener struct {
	t         *testing.T
	answers   []openerAnswer
	presented []string
}

type openerAnswer struct {
	grant portalGrant
	err   error
}

func (r *recordingOpener) open(_ context.Context, restoreToken string) (portalGrant, error) {
	r.t.Helper()

	if len(r.presented) >= len(r.answers) {
		r.t.Fatalf(
			"portal opened %d times, script has %d answers",
			len(r.presented)+1,
			len(r.answers),
		)
	}

	answer := r.answers[len(r.presented)]
	r.presented = append(r.presented, restoreToken)

	return answer.grant, answer.err
}

// grantWithToken builds a portal reply with a fresh restore token.
func grantWithToken(token string) openerAnswer {
	return openerAnswer{grant: portalGrant{eisFD: 7, restoreToken: token}}
}

// TestEstablishPortalGrant_RestoresStored expects a new
// token because use invalidates a restore token.
func TestEstablishPortalGrant_RestoresStored(t *testing.T) {
	store := &fakeTokenStore{token: storedToken}
	opener := &recordingOpener{t: t, answers: []openerAnswer{grantWithToken(nextToken)}}

	grant, err := establishPortalGrant(context.Background(), store, opener.open)
	if err != nil {
		t.Fatalf("establishPortalGrant() error = %v", err)
	}

	if grant.eisFD != 7 {
		t.Errorf("grant.eisFD = %d, want 7", grant.eisFD)
	}

	if len(opener.presented) != 1 || opener.presented[0] != storedToken {
		t.Errorf("portal attempts = %q, want one attempt presenting the stored token",
			opener.presented)
	}

	if store.cleared != 0 {
		t.Errorf("stored token cleared %d times, want 0", store.cleared)
	}

	if len(store.saved) != 1 || store.saved[0] != nextToken {
		t.Errorf("tokens saved = %q, want the token the grant returned", store.saved)
	}
}

func TestEstablishPortalGrant_NotPersistent(t *testing.T) {
	store := &fakeTokenStore{token: storedToken}
	opener := &recordingOpener{t: t, answers: []openerAnswer{grantWithToken("")}}

	_, err := establishPortalGrant(context.Background(), store, opener.open)
	if err != nil {
		t.Fatalf("establishPortalGrant() error = %v", err)
	}

	if store.cleared != 1 {
		t.Errorf("stored token cleared %d times, want 1", store.cleared)
	}

	if len(store.saved) != 0 {
		t.Errorf("tokens saved = %q, want none", store.saved)
	}
}

func TestEstablishPortalGrant_TokenRefused(t *testing.T) {
	store := &fakeTokenStore{token: revokedToken}
	opener := &recordingOpener{t: t, answers: []openerAnswer{
		{err: errNotRestorable},
		grantWithToken(freshToken),
	}}

	grant, err := establishPortalGrant(context.Background(), store, opener.open)
	if err != nil {
		t.Fatalf("establishPortalGrant() error = %v", err)
	}

	if grant.eisFD != 7 {
		t.Errorf("grant.eisFD = %d, want 7", grant.eisFD)
	}

	want := []string{revokedToken, ""}
	if len(opener.presented) != len(want) ||
		opener.presented[0] != want[0] || opener.presented[1] != want[1] {
		t.Errorf("portal attempts = %q, want %q", opener.presented, want)
	}

	if store.cleared != 1 {
		t.Errorf("stored token cleared %d times, want 1", store.cleared)
	}

	if len(store.saved) != 1 || store.saved[0] != freshToken {
		t.Errorf("tokens saved = %q, want the token the fresh grant returned", store.saved)
	}
}

func TestEstablishPortalGrant_PromptFails(t *testing.T) {
	store := &fakeTokenStore{token: revokedToken}
	opener := &recordingOpener{t: t, answers: []openerAnswer{
		{err: errNotRestorable},
		{err: errPortalRefused},
	}}

	_, err := establishPortalGrant(context.Background(), store, opener.open)
	if !errors.Is(err, errPortalRefused) {
		t.Fatalf("establishPortalGrant() error = %v, want %v", err, errPortalRefused)
	}

	if len(opener.presented) != 2 {
		t.Errorf("portal attempts = %d, want 2", len(opener.presented))
	}
}

func TestEstablishPortalGrant_UserCanceled(t *testing.T) {
	store := &fakeTokenStore{token: storedToken}
	opener := &recordingOpener{t: t, answers: []openerAnswer{
		{err: errPortalRequestCanceled},
	}}

	_, err := establishPortalGrant(context.Background(), store, opener.open)
	if !errors.Is(err, errPortalRequestCanceled) {
		t.Fatalf("establishPortalGrant() error = %v, want cancelation", err)
	}

	if len(opener.presented) != 1 {
		t.Errorf("portal attempts = %d, want 1", len(opener.presented))
	}

	if store.cleared != 0 {
		t.Errorf("stored token cleared %d times, want 0", store.cleared)
	}
}

func TestEstablishPortalGrant_OtherFailure(t *testing.T) {
	tests := []struct {
		name   string
		reason string
	}{
		{name: "before the token is sent", reason: "could not subscribe to the portal's replies"},
		{name: "after the grant completes", reason: "would not hand over an EIS socket"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			store := &fakeTokenStore{token: storedToken}
			failure := unrelatedToStoredGrant(
				derrors.New(derrors.CodeActionFailed, testCase.reason),
			)
			opener := &recordingOpener{t: t, answers: []openerAnswer{{err: failure}}}

			_, err := establishPortalGrant(context.Background(), store, opener.open)
			if err == nil {
				t.Fatal("establishPortalGrant() error = nil, want the handshake's failure")
			}

			if len(opener.presented) != 1 {
				t.Errorf("portal attempts = %d, want 1", len(opener.presented))
			}

			if store.cleared != 0 {
				t.Errorf("stored token cleared %d times, want 0", store.cleared)
			}

			// The marking must keep the original failure text for the user.
			if !derrors.IsCode(err, derrors.CodeActionFailed) {
				t.Errorf("error code = %q, want %q",
					derrors.GetCode(err), derrors.CodeActionFailed)
			}

			if !strings.Contains(err.Error(), testCase.reason) {
				t.Errorf("error = %q, want it to carry the underlying reason", err.Error())
			}
		})
	}
}

func TestEstablishPortalGrant_Unreachable(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "no session bus", err: derrors.New(derrors.CodeNotSupported, "no session bus")},
		{name: "handshake timed out", err: derrors.New(derrors.CodeTimeout, "no answer in time")},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			store := &fakeTokenStore{token: storedToken}
			opener := &recordingOpener{t: t, answers: []openerAnswer{{err: testCase.err}}}

			_, err := establishPortalGrant(context.Background(), store, opener.open)
			if err == nil {
				t.Fatal("establishPortalGrant() error = nil, want the portal's failure")
			}

			if len(opener.presented) != 1 {
				t.Errorf("portal attempts = %d, want 1", len(opener.presented))
			}

			if store.cleared != 0 {
				t.Errorf("stored token cleared %d times, want 0", store.cleared)
			}
		})
	}
}

// TestPromptingFallbackAllowed_SaidNo is for the KDE
// input fallback, liboeffis, which always prompts.
func TestPromptingFallbackAllowed_SaidNo(t *testing.T) {
	if promptingFallbackAllowed(errPortalRequestCanceled) {
		t.Error("a canceled consent request allows a prompting fallback, want refused")
	}

	if promptingFallbackAllowed(errPortalGrantYieldedNoDevices) {
		t.Error("a device-less grant allows a prompting fallback, want refused")
	}

	if !promptingFallbackAllowed(errPortalRefused) {
		t.Error("a portal failure refuses a prompting fallback, want allowed")
	}
}

func TestEstablishPortalGrant_NothingStored(t *testing.T) {
	store := &fakeTokenStore{}
	opener := &recordingOpener{t: t, answers: []openerAnswer{grantWithToken("first-token")}}

	_, err := establishPortalGrant(context.Background(), store, opener.open)
	if err != nil {
		t.Fatalf("establishPortalGrant() error = %v", err)
	}

	if len(opener.presented) != 1 || opener.presented[0] != "" {
		t.Errorf("portal attempts = %q, want one attempt presenting no token",
			opener.presented)
	}

	if len(store.saved) != 1 || store.saved[0] != "first-token" {
		t.Errorf("tokens saved = %q, want the token the grant returned", store.saved)
	}
}

func TestEstablishPortalGrant_StoreFails(t *testing.T) {
	store := &fakeTokenStore{saveErr: errStoreReadOnly}
	opener := &recordingOpener{t: t, answers: []openerAnswer{grantWithToken(nextToken)}}

	grant, err := establishPortalGrant(context.Background(), store, opener.open)
	if err != nil {
		t.Fatalf("establishPortalGrant() error = %v", err)
	}

	if grant.eisFD != 7 {
		t.Errorf("grant.eisFD = %d, want 7", grant.eisFD)
	}
}
