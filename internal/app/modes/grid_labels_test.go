package modes

import (
	"context"
	"image"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	gridcomponent "github.com/y3owk1n/neru/v2/internal/app/components/grid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// gridLabelHintChars is the hint alphabet a grid with no characters uses, and
// gridLabelHintLabels are the labels it gets. gridLabelGridChars are the grid's own
// characters.
const (
	gridLabelHintChars  = "qwerty"
	gridLabelHintLabels = "QWERTY"
	gridLabelGridChars  = "asdfghjkl"
)

func TestCreateGridInstance_ResolvedLabels(t *testing.T) {
	testCases := []struct {
		name           string
		gridCharacters string
		hintCharacters string
		rowLabels      string
		colLabels      string
		wantCharacters string
	}{
		{
			name:           "labels inferred from the grid characters",
			gridCharacters: "asdf",
			hintCharacters: gridLabelHintChars,
			wantCharacters: "ASDF",
		},
		{
			name:           "labels the user configured",
			gridCharacters: "asdf",
			hintCharacters: gridLabelHintChars,
			rowLabels:      "xy",
			colLabels:      "zw",
			wantCharacters: "ASDF",
		},
		{
			name:           "labels inferred through the hint-characters fallback",
			gridCharacters: "",
			hintCharacters: gridLabelHintChars,
			wantCharacters: gridLabelHintLabels,
		},
		{
			name:           "labels inferred from a character set too short to label with",
			gridCharacters: "a",
			hintCharacters: gridLabelHintChars,
			wantCharacters: strings.ToUpper(domainGrid.DefaultCharacters),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.Grid.Enabled = true
			cfg.Grid.Characters = testCase.gridCharacters
			cfg.Hints.HintCharacters = testCase.hintCharacters
			cfg.Grid.RowLabels = testCase.rowLabels
			cfg.Grid.ColLabels = testCase.colLabels
			cfg.ResolveGridLabels()

			handler := newGridLabelHandler(cfg)

			gridInstance := handler.createGridInstance(domain.CaptureScopeScreen)

			if got := gridInstance.RowLabels(); got != cfg.Grid.RowLabels {
				t.Errorf("grid RowLabels() = %q, want config's %q", got, cfg.Grid.RowLabels)
			}

			if got := gridInstance.ColLabels(); got != cfg.Grid.ColLabels {
				t.Errorf("grid ColLabels() = %q, want config's %q", got, cfg.Grid.ColLabels)
			}

			if got := gridInstance.Characters(); got != testCase.wantCharacters {
				t.Errorf("grid Characters() = %q, want %q", got, testCase.wantCharacters)
			}
		})
	}
}

func TestCreateGridInstance_MaxLabelLength(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Grid.Enabled = true
	cfg.Grid.Characters = "abcd"
	cfg.Grid.MaxLabelLength = 2
	cfg.ResolveGridLabels()

	gridInstance := newGridLabelHandler(cfg).createGridInstance(domain.CaptureScopeScreen)
	if got := gridInstance.MaxLabelLength(); got != 2 {
		t.Fatalf("grid MaxLabelLength() = %d, want 2", got)
	}

	for _, cell := range gridInstance.Cells() {
		if got := len(cell.Coordinate()); got > 2 {
			t.Fatalf("coordinate %q has length %d, want at most 2", cell.Coordinate(), got)
		}
	}
}

// newGridLabelHandler builds a minimal handler. The screen must be real,
// since a zero-area grid has no labels and would pass vacuously.
func newGridLabelHandler(cfg *config.Config) *Handler {
	var gridInstance *domainGrid.Grid

	gridContext := &gridcomponent.Context{}
	gridContext.SetGridInstance(&gridInstance)

	screen := image.Rect(0, 0, 1920, 1080)

	return newHandlerWithState(handlerState{
		config: cfg,
		logger: zap.NewNop(),
		grid:   &components.GridComponent{Context: gridContext},
		system: &portmocks.MockSystemPort{
			ScreenBoundsFunc: func(_ context.Context) (image.Rectangle, error) {
				return screen, nil
			},
		},
		overlayPort:  &portmocks.MockOverlayPort{},
		screenBounds: screen,
	})
}
