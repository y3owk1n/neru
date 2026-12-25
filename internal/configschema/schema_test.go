package configschema_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/y3owk1n/neru/v2/configs"
	"github.com/y3owk1n/neru/v2/internal/configschema"
	"github.com/y3owk1n/neru/v2/internal/schematest"
)

func TestRender_ShippedExamples(t *testing.T) {
	schema := renderedSchema(t)

	for _, name := range configs.ShippedExamples {
		document := decodeTOMLFile(t, filepath.Join("..", "..", "configs", name))

		err := schematest.Check(schema, schema, document, "")
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRender_DecoderShapes(t *testing.T) {
	schema := renderedSchema(t)

	tests := []struct {
		name     string
		document string
	}{
		{"binding of several steps", "[hotkeys]\n\"Primary+P\" = [\"hints\", \"idle\"]"},
		{
			"color per theme",
			"[mode_indicator.ui]\ntext_color = { light = \"#fff\", dark = \"#000000aa\" }",
		},
		{"unset color", "[mode_indicator.hints]\ntext_color = \"\""},
		{"solid palette color", "[theme.dark]\nsurface = \"#112233\""},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			document := decodeTOML(t, testCase.document)

			err := schematest.Check(schema, schema, document, "")
			if err != nil {
				t.Errorf("the schema refused %q: %v", testCase.document, err)
			}
		})
	}
}

// TestRender_DecoderDrops matters because the daemon ignores
// unknown keys and only refuses the rest at load.
func TestRender_DecoderDrops(t *testing.T) {
	schema := renderedSchema(t)

	tests := []struct {
		name     string
		document string
	}{
		{"unknown top-level key", "bogus_key = 1"},
		{"misspelled key", "[hints]\nenabeld = true"},
		{"wrong type", "[hints]\nenabled = \"yes\""},
		{"not a color", "[mode_indicator.ui]\ntext_color = \"red\""},
		{"unknown color theme", "[mode_indicator.ui]\ntext_color = { dim = \"#fff\" }"},
		{"step that is not a string", "[hotkeys]\n\"Primary+P\" = 1"},
		{"list holding a non-string step", "[hotkeys]\n\"Primary+P\" = [\"hints\", 1]"},
		{"named palette color", "[theme.light]\nsurface = \"red\""},
		{"palette color with alpha", "[theme.light]\nsurface = \"#FF0000AA\""},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			document := decodeTOML(t, testCase.document)

			if schematest.Check(schema, schema, document, "") == nil {
				t.Errorf("the schema accepted %q", testCase.document)
			}
		})
	}
}

func renderedSchema(t *testing.T) map[string]any {
	t.Helper()

	out, err := configschema.Render()
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var schema map[string]any

	err = json.Unmarshal(out, &schema)
	if err != nil {
		t.Fatalf("the schema is not JSON: %v", err)
	}

	return schema
}

func decodeTOML(t *testing.T, text string) map[string]any {
	t.Helper()

	var document map[string]any

	_, err := toml.Decode(text, &document)
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}

	return document
}

func decodeTOMLFile(t *testing.T, path string) map[string]any {
	t.Helper()

	var document map[string]any

	_, err := toml.DecodeFile(path, &document)
	if err != nil {
		t.Fatalf("DecodeFile(%s) error = %v", path, err)
	}

	return document
}
