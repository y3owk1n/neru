package keyfeed

import (
	"context"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Adapter implements ports.KeyFeedPort. Normalization is shared. Only postKey
// is per platform.
type Adapter struct {
	logger *zap.Logger
}

// NewAdapter creates a KeyFeed adapter. A nil logger is replaced with a no-op.
func NewAdapter(logger *zap.Logger) *Adapter {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Adapter{logger: logger.Named("keyfeed")}
}

// Feed posts a single key or chord to the focused application.
func (a *Adapter) Feed(ctx context.Context, key string) error {
	select {
	case <-ctx.Done():
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "operation canceled")
	default:
	}

	normalized, err := NormalizeKeyForFeed(key)
	if err != nil {
		return err
	}

	a.logger.Debug("Feeding key to focused application")

	return postKey(normalized)
}

var _ ports.KeyFeedPort = (*Adapter)(nil)

// NormalizeKeyForFeed normalizes a key for posting. A lone uppercase letter
// with no modifier gets Shift added so it types uppercase. An unknown modifier
// is refused, since a backend would drop it and type the bare key.
func NormalizeKeyForFeed(key string) (string, error) {
	trimmed := strings.TrimSpace(key)

	isSingleUppercase := len(trimmed) == 1 && trimmed[0] >= 'A' && trimmed[0] <= 'Z'

	trimmed, err := resolveFeedModifiers(trimmed)
	if err != nil {
		return "", err
	}

	normalized := keyvocab.CanonicalHotkeyForPlatform(trimmed)
	if normalized == "" {
		return "", derrors.New(derrors.CodeInvalidInput, "key is required")
	}

	if isSingleUppercase && !strings.Contains(normalized, "+") {
		normalized = "Shift+" + normalized
	}

	return normalized, nil
}

// resolveFeedModifiers refuses a modifier token Neru does not know and spells
// aliases only CanonicalModifier knows ("win") canonically.
func resolveFeedModifiers(key string) (string, error) {
	parts := strings.Split(key, "+")

	for idx, part := range parts[:len(parts)-1] {
		// An empty token is a "+" key, which the backend refuses in its own words.
		if strings.TrimSpace(part) == "" {
			continue
		}

		switch keyvocab.ComparisonModifier(part, keyvocab.ModifierCmd) {
		case keyvocab.ModifierCmd,
			keyvocab.ModifierCtrl,
			keyvocab.ModifierAlt,
			keyvocab.ModifierShift:
			continue
		}

		canonical := keyvocab.CanonicalModifier(part)
		if canonical == "" {
			return "", derrors.Newf(derrors.CodeInvalidInput, "unknown modifier %q", part)
		}

		parts[idx] = canonical
	}

	return strings.Join(parts, "+"), nil
}
