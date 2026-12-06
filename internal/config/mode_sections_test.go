package config_test

import (
	"reflect"
	"testing"

	"github.com/y3owk1n/neru/internal/config"
)

// TestEveryModeSectionIsInTheRegistry fails when a section of Config carries
// a mode hotkey table that ModeSections does not list. The validators and the
// loader read that list, so they would skip such a section and report nothing.
func TestEveryModeSectionIsInTheRegistry(t *testing.T) {
	cfg := config.DefaultConfig()

	listed := map[*map[string]config.StringOrStringArray]bool{}
	for _, section := range cfg.ModeSections() {
		listed[section.Hotkeys] = true
	}

	tableType := reflect.TypeFor[map[string]config.StringOrStringArray]()
	root := reflect.ValueOf(cfg).Elem()

	for idx := range root.NumField() {
		field := root.Field(idx)
		if field.Kind() != reflect.Struct {
			continue
		}

		hotkeys := field.FieldByName("Hotkeys")
		if !hotkeys.IsValid() || hotkeys.Type() != tableType {
			continue
		}

		table, _ := reflect.TypeAssert[*map[string]config.StringOrStringArray](hotkeys.Addr())
		if !listed[table] {
			t.Errorf("Config.%s has a mode hotkey table that ModeSections does not list",
				root.Type().Field(idx).Name)
		}
	}
}
