package fontcache

import (
	"sync"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// maxMeasurements caps a Measurer's entries. When full it clears and starts
// over, cheaper than tracking which entries are still in use.
const maxMeasurements = 4096

// measureKey holds every input a measurement depends on.
type measureKey struct {
	text   string
	family string
	size   float64
	bold   bool
}

// Measurer caches text measurements per string and font. Safe for concurrent
// use.
//
// It holds at most maxMeasurements entries and clears when full. Failures
// aren't cached, so a briefly unusable text layer is asked again.
type Measurer struct {
	mu      sync.RWMutex
	entries map[measureKey]ports.TextMetrics
	measure func(text, family string, size float64, bold bool) (ports.TextMetrics, error)
}

// NewMeasurer returns a Measurer that remembers what measure returns.
func NewMeasurer(
	measure func(text, family string, size float64, bold bool) (ports.TextMetrics, error),
) *Measurer {
	return &Measurer{
		entries: make(map[measureKey]ports.TextMetrics),
		measure: measure,
	}
}

// Measure implements ports.TextMeasurer.
func (m *Measurer) Measure(
	text, family string,
	size float64,
	bold bool,
) (ports.TextMetrics, error) {
	key := measureKey{text: text, family: family, size: size, bold: bold}

	m.mu.RLock()
	cached, ok := m.entries[key]
	m.mu.RUnlock()

	if ok {
		return cached, nil
	}

	metrics, err := m.measure(text, family, size, bold)
	if err != nil {
		return ports.TextMetrics{}, err
	}

	m.mu.Lock()
	if len(m.entries) >= maxMeasurements {
		clear(m.entries)
	}

	m.entries[key] = metrics
	m.mu.Unlock()

	return metrics, nil
}
