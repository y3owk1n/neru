//go:build linux

package atspi

import (
	"errors"
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/kwin"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

const (
	// titleKonsoleBash is the caption of the window the tests below cache.
	titleKonsoleBash = "~ : bash"

	// nameFirefoxX11 is Firefox's resourceName, which differs from its
	// resourceClass, so either has to match.
	nameFirefoxX11 = "navigator"
)

// errTestKWinAbsent is a sample install failure. The test expects its text to
// survive the wrap.
var errTestKWinAbsent = errors.New("the KWin geometry script could not be loaded")

// fakeKWinGeometry is a fake of the process-wide bridge.
type fakeKWinGeometry struct {
	window kwin.Window
	cached bool
	err    error
}

func (f fakeKWinGeometry) EnsureStarted() {}

func (f fakeKWinGeometry) Focused() (kwin.Window, bool, error) {
	return f.window, f.cached, f.err
}

func kwinSourceWith(geometry kwinGeometry) *kwinOriginSource {
	return &kwinOriginSource{logger: zap.NewNop(), geometry: geometry}
}

// cachedKonsole is a window KWin reported, sized to match the frame below so
// size never decides the result.
func cachedKonsole(title string) kwin.Window {
	return kwin.Window{
		Rect:  image.Rect(100, 50, 900, 650),
		Class: appKonsole,
		Title: title,
	}
}

// konsoleFrame is the AT-SPI frame under test, with the same size and its
// compositor identity.
func konsoleFrame(appID, title string) windowFrame {
	return windowFrame{Width: 800, Height: 600, FocusedAppID: appID, FocusedTitle: title}
}

func TestKWinOriginSource_MatchingWindow(t *testing.T) {
	source := kwinSourceWith(fakeKWinGeometry{
		window: cachedKonsole(titleKonsoleBash),
		cached: true,
	})

	origin, ok, err := source.originFor(konsoleFrame(appKonsole, titleKonsoleBash))
	if !ok || err != nil {
		t.Fatalf("originFor() = (%v, %v, %v), want the cached origin", origin, ok, err)
	}

	if want := image.Pt(100, 50); origin != want {
		t.Errorf("originFor() = %v, want %v", origin, want)
	}
}

func TestKWinOriginSource_OtherApp(t *testing.T) {
	source := kwinSourceWith(fakeKWinGeometry{
		window: cachedKonsole(titleKonsoleBash),
		cached: true,
	})

	origin, ok, err := source.originFor(konsoleFrame("kate", "untitled — Kate"))
	if ok || err != nil {
		t.Fatalf("originFor() = (%v, %v, %v), want no origin and no error — the "+
			"cached rectangle belongs to another window, and hints fall back to "+
			"window-relative rather than to the wrong screen position", origin, ok, err)
	}
}

// TestKWinOriginSource_SiblingWindow is #972.
func TestKWinOriginSource_SiblingWindow(t *testing.T) {
	source := kwinSourceWith(fakeKWinGeometry{
		window: cachedKonsole(titleKonsoleBash),
		cached: true,
	})

	origin, ok, err := source.originFor(konsoleFrame(appKonsole, "/var/log : less"))
	if ok || err != nil {
		t.Fatalf("originFor() = (%v, %v, %v), want no origin — two same-sized "+
			"windows of one application are what the size check cannot tell apart",
			origin, ok, err)
	}
}

func TestKWinOriginSource_IDSpelling(t *testing.T) {
	cases := []struct {
		name  string
		class string
		app   string
		appID string
	}{
		{"identical", appKonsole, appKonsole, appKonsole},
		{"different case", "Konsole", appKonsole, appKonsole},
		{"reverse-dns on the compositor side", appKonsole, appKonsole, appKonsoleDotted},
		{"reverse-dns on the script side", appKonsoleDotted, appKonsole, appKonsole},
		// An XWayland window's two identifiers disagree, and app_id comes
		// from either. Match both.
		{"app_id built from resourceClass", appFirefox, nameFirefoxX11, appFirefox},
		{"app_id built from resourceName", appFirefox, nameFirefoxX11, nameFirefoxX11},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			window := cachedKonsole(titleKonsoleBash)
			window.Class, window.Name = testCase.class, testCase.app

			source := kwinSourceWith(fakeKWinGeometry{window: window, cached: true})

			_, ok, err := source.originFor(konsoleFrame(testCase.appID, titleKonsoleBash))
			if !ok || err != nil {
				t.Errorf("originFor() = (%v, %v) for class %q / name %q against "+
					"app_id %q, want the origin",
					ok, err, testCase.class, testCase.app, testCase.appID)
			}
		})
	}
}

func TestKWinTitleMatches(t *testing.T) {
	cases := []struct {
		name    string
		caption string
		focused string
		want    bool
	}{
		{"identical", titleKonsoleBash, titleKonsoleBash, true},
		{"whitespace only", "  ~ : bash ", titleKonsoleBash, true},
		{"kwin appended a shortcut suffix", "Kate {Ctrl+1}", "Kate", true},
		{"the compositor carried the suffix", "Kate", "Kate {Ctrl+1}", true},
		{"different documents", "notes.md — Kate", "main.go — Kate", false},
		{"different applications entirely", titleKonsoleBash, "untitled — Kate", false},
		{"no caption to compare", "", titleKonsoleBash, true},
		{"no focused title to compare", titleKonsoleBash, "", true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := kwinTitleMatches(testCase.caption, testCase.focused); got != testCase.want {
				t.Errorf("kwinTitleMatches(%q, %q) = %v, want %v",
					testCase.caption, testCase.focused, got, testCase.want)
			}
		})
	}
}

func TestKWinOriginSource_NoIdentity(t *testing.T) {
	cases := []struct {
		name   string
		window kwin.Window
		frame  windowFrame
	}{
		{
			name:   "the compositor reported no identity",
			window: cachedKonsole(titleKonsoleBash),
			frame:  konsoleFrame("", ""),
		},
		{
			name:   "the script reported no identifiers or caption",
			window: kwin.Window{Rect: image.Rect(100, 50, 900, 650)},
			frame:  konsoleFrame(appKonsole, titleKonsoleBash),
		},
		{
			name:   "only the titles are missing",
			window: cachedKonsole(""),
			frame:  konsoleFrame(appKonsole, ""),
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			source := kwinSourceWith(fakeKWinGeometry{window: testCase.window, cached: true})

			_, ok, err := source.originFor(testCase.frame)
			if !ok || err != nil {
				t.Errorf("originFor() = (%v, %v), want the origin — an identity "+
					"nobody reported is not a mismatch", ok, err)
			}
		})
	}
}

func TestKWinOriginSource_SizeMismatch(t *testing.T) {
	window := cachedKonsole(titleKonsoleBash)
	window.Rect = image.Rect(100, 50, 1300, 950)

	source := kwinSourceWith(fakeKWinGeometry{window: window, cached: true})

	origin, ok, err := source.originFor(konsoleFrame(appKonsole, titleKonsoleBash))
	if ok || err != nil {
		t.Fatalf("originFor() = (%v, %v, %v), want no origin", origin, ok, err)
	}
}

func TestKWinOriginSource_NothingCached(t *testing.T) {
	source := kwinSourceWith(fakeKWinGeometry{})

	origin, ok, err := source.originFor(konsoleFrame(appKonsole, titleKonsoleBash))
	if ok || err != nil {
		t.Fatalf("originFor() = (%v, %v, %v), want (empty, false, nil)", origin, ok, err)
	}
}

func TestKWinOriginSource_FailedInstall(t *testing.T) {
	source := kwinSourceWith(fakeKWinGeometry{err: errTestKWinAbsent})

	_, ok, err := source.originFor(konsoleFrame(appKonsole, titleKonsoleBash))
	if ok {
		t.Fatal("originFor() reported an origin from a bridge that never installed")
	}

	if !errors.Is(err, errTestKWinAbsent) {
		t.Errorf("originFor() error = %v, want it to carry %v", err, errTestKWinAbsent)
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("originFor() code = %v, want %v — what a person has to do about "+
			"this is not check a permission", derrors.GetCode(err), derrors.CodeNotSupported)
	}
}
