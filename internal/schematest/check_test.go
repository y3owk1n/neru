package schematest_test

import (
	"errors"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/schematest"
)

// The words the cases below repeat.
const (
	keyType    = "type"
	typeString = "string"
	keyName    = "name"
	keyTags    = "tags"
	validName  = "abc"
)

func TestCheck_UnknownKeyword(t *testing.T) {
	node := map[string]any{keyType: typeString, "minLength": float64(1)}

	err := schematest.Check(node, node, "", keyName)
	if !errors.Is(err, schematest.ErrUnknownKeyword) {
		t.Errorf("Check() error = %v, want %v", err, schematest.ErrUnknownKeyword)
	}
}

func TestCheck_KnownKeywords(t *testing.T) {
	node := map[string]any{
		keyType:                "object",
		"required":             []any{keyName},
		"additionalProperties": false,
		"properties": map[string]any{
			keyName: map[string]any{keyType: typeString, "pattern": "^a"},
			keyTags: map[string]any{keyType: "array", "items": map[string]any{keyType: typeString}},
		},
	}

	tests := []struct {
		name  string
		value map[string]any
		valid bool
	}{
		{"matches", map[string]any{keyName: validName, keyTags: []any{"x"}}, true},
		{"missing a required key", map[string]any{keyTags: []any{}}, false},
		{"unknown key", map[string]any{keyName: validName, "other": true}, false},
		{"pattern not matched", map[string]any{keyName: "xyz"}, false},
		{"item of the wrong type", map[string]any{keyName: validName, keyTags: []any{1.0}}, false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := schematest.Check(node, node, testCase.value, "")
			if (err == nil) != testCase.valid {
				t.Errorf(
					"Check(%v) error = %v, want valid = %t",
					testCase.value,
					err,
					testCase.valid,
				)
			}
		})
	}
}
