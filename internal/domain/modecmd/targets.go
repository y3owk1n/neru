package modecmd

import (
	"encoding/json"
)

// Target is one place a caller gives hints mode to label, skipping the scan.
// Keys match `neru query hints` output, so a query's answer can be filtered
// and passed back. Only the bounds are required, in move_mouse coordinates.
type Target struct {
	X           int    `json:"x"`
	Y           int    `json:"y"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Role        string `json:"role,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Value       string `json:"value,omitempty"`
}

// targetsDocument is the JSON a rendering writes --targets back out as.
type targetsDocument struct {
	Hints []Target `json:"hints"`
}

// writtenTarget is a target as written. A missing bound is nil, so it can't
// pass as a zero coordinate.
type writtenTarget struct {
	X           *int   `json:"x"`
	Y           *int   `json:"y"`
	Width       *int   `json:"width"`
	Height      *int   `json:"height"`
	Role        string `json:"role"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Value       string `json:"value"`
}

// parseTargets reads --targets. It needs at least one target, each with all
// four bounds and positive size. Unknown keys such as the query's label are
// ignored.
func parseTargets(value string) ([]Target, error) {
	var document struct {
		Hints []writtenTarget `json:"hints"`
	}

	err := json.Unmarshal([]byte(value), &document)
	if err != nil || len(document.Hints) == 0 {
		return nil, invalid(msgTargetsValue)
	}

	targets := make([]Target, 0, len(document.Hints))

	for _, written := range document.Hints {
		if written.X == nil || written.Y == nil || written.Width == nil || written.Height == nil ||
			*written.Width <= 0 || *written.Height <= 0 {
			return nil, invalid(msgTargetsValue)
		}

		targets = append(targets, Target{
			X:           *written.X,
			Y:           *written.Y,
			Width:       *written.Width,
			Height:      *written.Height,
			Role:        written.Role,
			Title:       written.Title,
			Description: written.Description,
			Value:       written.Value,
		})
	}

	return targets, nil
}

// renderTargets writes the targets back out as the JSON they were read from.
func renderTargets(activation Activation) []string {
	if activation.Targets == nil {
		return nil
	}

	encoded, _ := json.Marshal( //nolint:errchkjson // ints and strings always encode
		targetsDocument{Hints: activation.Targets},
	)

	return []string{FlagTargets.Assign(string(encoded))}
}
