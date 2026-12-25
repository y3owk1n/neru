package architecture_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
)

// defaultExample is the shipped config that shows every option. The other
// three show one mode each and are partial on purpose.
const defaultExample = "default-config.toml"

// Why an option can be missing from the example, in the order the rules apply.
const (
	// A config.Color is written as one value. ResolveThemeDefaults() fills its
	// light and dark leaves from the theme palette.
	exemptColorLeaf = "leaf beneath a config.Color field"
	// A collection that ships empty has nothing to show.
	exemptEmptyCollection = "collection option that is empty by default"
	// Fields of a repeated table that ships empty, like app_configs and layers.
	// Most legitimate absences are these.
	exemptInsideEmptyCollection = "sub-field of a collection option that is empty by default"
)

// exemptedOptions lists options with no example line and no structural reason
// to lack one. Empty on purpose. Any entry needs a written reason.
var exemptedOptions = map[string]string{}

// minSchemaOptions is the fewest leaf options the walk may find. It finds
// about 350 today.
const minSchemaOptions = 200

// colorType is the struct the by type exemption keys on. Color has exactly
// Light and Dark (internal/config/color.go). ThemeConfig.Light and .Dark are
// ThemePalette and follow the normal rule.
var colorType = reflect.TypeFor[config.Color]()

// colorLeaves are the two leaf keys the by-type exemption skips.
var colorLeaves = []string{"light", "dark"}

// stringOrArrayType is a slice in Go but one TOML value, a string or an array
// (internal/config/keys.go). The by kind exemption skips it, since a nil
// default here means no default.
var stringOrArrayType = reflect.TypeFor[config.StringOrStringArray]()

// bareKey matches an unquoted TOML key, the form every schema option takes.
// Quoted keys are user keys in the hotkey and macro tables.
var bareKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// configOption is one leaf of the schema, addressed the way a user writes it.
type configOption struct {
	path string
	// exemption is why the option needs no example line, or "" when it needs one.
	exemption string
}

// schemaField is one struct field the walk passes, intermediate tables
// included, with its Go name. The default check in config_chain_test.go reads
// composite literals and needs Go names.
type schemaField struct {
	// owner is the name of the struct type that declares the field.
	owner string
	// name is the Go field name a default assigns by.
	name string
	// path is the TOML path, for failure messages.
	path string
	// exemption is why the field needs no explicit default, or "" when it does.
	exemption string
}

// configSchema is config.Config reflected into TOML terms.
type configSchema struct {
	t       *testing.T
	options []configOption
	fields  []schemaField
	// colorNodes holds the path of each config.Color field. The example checks
	// use its two leaves. The platform support declaration uses the node.
	colorNodes []string
}

// See docs/adr/0006-config-options-get-guardrails-not-generation.md.
func TestConfigExampleOptions(t *testing.T) {
	schema := reflectConfigSchema(t)
	present := defaultExampleKeyPaths(t)

	for _, option := range schema.options {
		// Rules 1 and 2, structural, applied during the walk.
		if option.exemption != "" {
			continue
		}

		// Rule 3, named.
		if _, ok := exemptedOptions[option.path]; ok {
			continue
		}

		if present[option.path] {
			continue
		}

		t.Errorf(
			"config option %q has no line in configs/%s; add one — commented out "+
				"if the option has no default, since an uncommented empty value "+
				"asserts a default that does not exist",
			option.path, defaultExample,
		)
	}
}

func TestConfigExampleExemptions(t *testing.T) {
	schema := reflectConfigSchema(t)
	present := defaultExampleKeyPaths(t)

	// The by type rule skips every leaf under a config.Color, which is exact
	// only while Color has these two leaves.
	var leaves []string

	for field := range colorType.Fields() {
		name, _ := tomlFieldName(t, colorType, field)
		leaves = append(leaves, name)
	}

	if !slices.Equal(leaves, colorLeaves) {
		t.Errorf(
			"config.Color now writes %v, not %v; the by-type exemption skips "+
				"every leaf beneath a Color field, so a new one would be exempted "+
				"without anyone deciding it should be",
			leaves, colorLeaves,
		)
	}

	// The named allowlist can only shrink.
	isOption := make(map[string]bool, len(schema.options))
	for _, option := range schema.options {
		isOption[option.path] = true
	}

	for path, reason := range exemptedOptions {
		switch {
		case !isOption[path]:
			t.Errorf(
				"exemptedOptions names %q, which is not a config option; "+
					"drop the entry (%s)",
				path, reason,
			)
		case present[path]:
			t.Errorf(
				"exemptedOptions names %q, which configs/%s now writes; "+
					"drop the entry (%s)",
				path, defaultExample, reason,
			)
		}
	}
}

// reflectConfigSchema walks config.Config against its defaults, which the
// second exemption needs to see whether a collection ships empty.
func reflectConfigSchema(t *testing.T) *configSchema {
	t.Helper()

	defaults := config.DefaultConfig()
	schema := &configSchema{t: t}

	value := reflect.ValueOf(*defaults)
	schema.walkStruct(value.Type(), value, "", "")

	if len(schema.options) < minSchemaOptions {
		t.Fatalf(
			"reflected only %d config options, expected at least %d; "+
				"the walk is broken and every check here would pass vacuously",
			len(schema.options), minSchemaOptions,
		)
	}

	return schema
}

func (s *configSchema) walkStruct(typ reflect.Type, val reflect.Value, prefix, exemption string) {
	for index := range typ.NumField() {
		field := typ.Field(index)
		if !field.IsExported() {
			continue
		}

		name, freeForm := tomlFieldName(s.t, typ, field)
		path := joinPath(prefix, name)

		fieldVal := reflect.Value{}
		if val.IsValid() {
			fieldVal = val.Field(index)
		}

		// An empty collection needs no explicit default (nil and empty read the
		// same). A forgotten non-empty default slips through. Scalars get no
		// pass, so a grid.row_labels left "" is caught.
		fieldExemption := exemption
		if fieldExemption == "" && isEmptyCollection(field.Type, fieldVal) {
			fieldExemption = exemptEmptyCollection
		}

		s.fields = append(s.fields, schemaField{
			owner:     typ.Name(),
			name:      field.Name,
			path:      path,
			exemption: fieldExemption,
		})

		if freeForm {
			// internal/config/loader/load.go reads these off the raw map, since
			// their keys are user key combinations. Nothing below is a schema
			// path.
			continue
		}

		s.walkValue(field.Type, fieldVal, path, exemption)
	}
}

func (s *configSchema) walkValue(typ reflect.Type, val reflect.Value, path, exemption string) {
	switch {
	case typ.Kind() == reflect.Pointer:
		// An optional override: its shape is the pointed-to type, and a nil
		// default says nothing about whether the option needs a line.
		s.walkValue(typ.Elem(), reflect.Value{}, path, exemption)
	case typ == colorType:
		// Exemption 1, structural by type.
		s.colorNodes = append(s.colorNodes, path)

		for _, leaf := range colorLeaves {
			s.record(joinPath(path, leaf), exemptColorLeaf)
		}
	case typ == stringOrArrayType:
		s.record(path, exemption)
	case typ.Kind() == reflect.Struct:
		s.walkStruct(typ, val, path, exemption)
	case typ.Kind() == reflect.Slice, typ.Kind() == reflect.Map:
		s.walkCollection(typ, val, path, exemption)
	default:
		s.record(path, exemption)
	}
}

func (s *configSchema) walkCollection(
	typ reflect.Type,
	val reflect.Value,
	path, exemption string,
) {
	// Exemption 2, structural by kind.
	if exemption == "" && isEmptyCollection(typ, val) {
		exemption = exemptEmptyCollection
	}

	s.record(path, exemption)

	if typ.Kind() == reflect.Map {
		// Map keys come from the user.
		return
	}

	// A repeated table ([[app_configs]], [[layers]]) still has a declared
	// shape, so the walk goes into its fields.
	elem := typ.Elem()
	for elem.Kind() == reflect.Pointer {
		elem = elem.Elem()
	}

	if elem.Kind() != reflect.Struct || elem == colorType {
		return
	}

	inherited := exemption
	if inherited == exemptEmptyCollection {
		inherited = exemptInsideEmptyCollection
	}

	s.walkStruct(elem, reflect.Value{}, path, inherited)
}

func (s *configSchema) record(path, exemption string) {
	s.options = append(s.options, configOption{path: path, exemption: exemption})
}

func joinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}

	return prefix + "." + name
}

// tomlFieldName returns a field's written name and whether its contents are
// free form. A toml:"-" field (the hotkey tables) is still written, so its
// name comes from the json tag and its contents are user keys.
func tomlFieldName(t *testing.T, owner reflect.Type, field reflect.StructField) (string, bool) {
	t.Helper()

	name, _, _ := strings.Cut(field.Tag.Get("toml"), ",")

	switch name {
	case "":
		t.Fatalf(
			"%s.%s carries no toml tag; the schema cannot name it, so no "+
				"projection of it can be checked",
			owner.Name(), field.Name,
		)
	case "-":
		jsonName, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if jsonName == "" || jsonName == "-" {
			t.Fatalf(
				"%s.%s is toml:\"-\" with no json name to fall back on",
				owner.Name(), field.Name,
			)
		}

		return jsonName, true
	}

	return name, false
}

func defaultExampleKeyPaths(t *testing.T) map[string]bool {
	t.Helper()

	return exampleKeyPaths(t, filepath.Join(findRepoRoot(t), "configs", defaultExample))
}

// exampleKeyPaths reads the option paths an example file writes, commented
// lines included (options with no default are shown commented). Live and
// commented lines track tables separately, so a commented header can't move
// live keys under the wrong table.
func exampleKeyPaths(t *testing.T, path string) map[string]bool {
	t.Helper()

	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}

	present := make(map[string]bool)
	liveTable, commentedTable := "", ""

	for raw := range strings.SplitSeq(string(contents), "\n") {
		trimmed := strings.TrimSpace(raw)
		commented := strings.HasPrefix(trimmed, "#")
		line := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))

		if table, isHeader := tableHeader(line); isHeader {
			commentedTable = table

			if !commented {
				liveTable = table
			}

			continue
		}

		key, _, found := strings.Cut(line, "=")
		if !found {
			continue
		}

		key = strings.TrimSpace(key)
		if !bareKey.MatchString(key) {
			continue
		}

		table := liveTable
		if commented {
			table = commentedTable
		}

		present[joinPath(table, key)] = true
	}

	return present
}

// tableHeader reads a [table] or [[array.of.tables]] header.
func tableHeader(line string) (string, bool) {
	switch {
	case strings.HasPrefix(line, "[["):
		return strings.TrimSuffix(strings.TrimPrefix(line, "[["), "]]"), true
	case strings.HasPrefix(line, "["):
		return strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"), true
	}

	return "", false
}

// isEmptyCollection reports whether a default value is a slice or map that
// ships empty. StringOrStringArray is excluded, since empty there means no
// default.
func isEmptyCollection(typ reflect.Type, val reflect.Value) bool {
	if typ == stringOrArrayType {
		return false
	}

	if typ.Kind() != reflect.Slice && typ.Kind() != reflect.Map {
		return false
	}

	return !val.IsValid() || val.Len() == 0
}
