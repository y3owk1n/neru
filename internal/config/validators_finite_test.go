package config_test

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
)

// minFloatFields keeps the sweep from passing vacuously.
const minFloatFields = 20

// mapFixtureKey is the key the sweep uses when a float sits under a map (a
// custom mode name, for example).
const mapFixtureKey = "sweep"

func TestConfig_ValidateFinite(t *testing.T) {
	routes := floatFieldRoutes(t)
	if len(routes) < minFloatFields {
		t.Fatalf(
			"found %d float fields, expected at least %d; the walk is broken",
			len(routes),
			minFloatFields,
		)
	}

	for _, route := range routes {
		for name, value := range map[string]float64{
			"nan":  math.NaN(),
			"inf":  math.Inf(1),
			"-inf": math.Inf(-1),
		} {
			t.Run(route.String()+"="+name, func(t *testing.T) {
				cfg := config.DefaultConfig()
				route.set(t, reflect.ValueOf(cfg).Elem(), value)

				err := cfg.Validate()
				if err == nil {
					t.Fatalf("%s = %s was accepted, want rejected", route, name)
				}

				if !strings.Contains(err.Error(), route.String()) {
					t.Errorf("%s = %s rejected without naming the field: %v", route, name, err)
				}
			})
		}
	}
}

// floatRoute is the path from the schema root to one float, one hop per field
// or collection.
type floatRoute []routeHop

type routeHop struct {
	// name is the toml field name, empty for a final hop into a collection.
	name string
	kind reflect.Kind // the container met before the field: Pointer, Slice, Array, Map or Invalid
}

// String returns the path the validator reports, toml names joined by dots
// with the fixture key for maps.
func (r floatRoute) String() string {
	parts := make([]string, 0, len(r))

	for _, hop := range r {
		if hop.kind == reflect.Map {
			parts = append(parts, mapFixtureKey)
		}

		if hop.name != "" {
			parts = append(parts, hop.name)
		}
	}

	return strings.Join(parts, ".")
}

// set walks the route on a live config, allocating a pointer, a one-element
// slice or a one-entry map wherever the route crosses one, then writes value.
func (r floatRoute) set(t *testing.T, val reflect.Value, value float64) {
	t.Helper()

	for hop := range r {
		val = enterContainer(val)

		if val.Kind() == reflect.Map {
			// Map elements aren't addressable, so write a fresh element and
			// store it.
			if val.IsNil() {
				val.Set(reflect.MakeMap(val.Type()))
			}

			elem := reflect.New(val.Type().Elem()).Elem()
			if r[hop].name == "" {
				enterContainer(elem).SetFloat(value)
			} else {
				r[hop:].set(t, elem, value)
			}

			val.SetMapIndex(reflect.ValueOf(mapFixtureKey), elem)

			return
		}

		if r[hop].name == "" {
			break
		}

		typ := val.Type()
		found := false

		for index := range typ.NumField() {
			name, _, _ := strings.Cut(typ.Field(index).Tag.Get("toml"), ",")
			if name == r[hop].name {
				val = val.Field(index)
				found = true

				break
			}
		}

		if !found {
			t.Fatalf("no field %q on %s while resolving %s", r[hop].name, typ.Name(), r)
		}
	}

	enterContainer(val).SetFloat(value)
}

// enterContainer returns the settable value behind pointers, slices and
// arrays, allocating as needed. A map is returned as is.
func enterContainer(val reflect.Value) reflect.Value {
	for {
		switch val.Kind() { //nolint:exhaustive // only the kinds the schema nests through
		case reflect.Pointer:
			if val.IsNil() {
				val.Set(reflect.New(val.Type().Elem()))
			}

			val = val.Elem()
		case reflect.Slice:
			if val.Len() == 0 {
				val.Set(reflect.Append(val, reflect.Zero(val.Type().Elem())))
			}

			val = val.Index(0)
		case reflect.Array:
			val = val.Index(0)
		default:
			return val
		}
	}
}

// floatFieldRoutes lists every float in the schema by walking types.
func floatFieldRoutes(t *testing.T) []floatRoute {
	t.Helper()

	return floatRoutesOf(reflect.TypeFor[config.Config]())
}

func TestFloatRoutes_Shapes(t *testing.T) {
	type leaf struct {
		Ratio float64 `toml:"ratio"`
	}

	type fixture struct {
		Direct float64            `toml:"direct"`
		Ptr    *float64           `toml:"ptr"`
		List   []leaf             `toml:"list"`
		Table  map[string]leaf    `toml:"table"`
		Rates  map[string]float64 `toml:"rates"`
		Pair   [2]float64         `toml:"pair"`
		Deep   *struct {
			Items []*leaf `toml:"items"`
		} `toml:"deep"`
	}

	want := []string{
		"direct",
		"ptr",
		"list.ratio",
		"table.sweep.ratio",
		"rates.sweep",
		"pair",
		"deep.items.ratio",
	}

	routes := floatRoutesOf(reflect.TypeFor[fixture]())

	got := make([]string, 0, len(routes))
	for _, route := range routes {
		got = append(got, route.String())
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}

	for _, route := range routes {
		var cfg fixture

		route.set(t, reflect.ValueOf(&cfg).Elem(), math.NaN())

		err := config.FiniteFloats(reflect.ValueOf(cfg))
		if err == nil || !strings.Contains(err.Error(), route.String()) {
			t.Errorf("%s: set wrote somewhere the validator did not name: %v", route, err)
		}
	}
}

func floatRoutesOf(root reflect.Type) []floatRoute {
	var routes []floatRoute

	var walk func(typ reflect.Type, route floatRoute, via reflect.Kind)

	walk = func(typ reflect.Type, route floatRoute, via reflect.Kind) {
		switch typ.Kind() { //nolint:exhaustive // only the kinds that can hold or contain a float matter
		case reflect.Float32, reflect.Float64:
			if via != reflect.Invalid {
				// Float directly in a collection, so no field name.
				route = append(append(floatRoute{}, route...), routeHop{kind: via})
			}

			routes = append(routes, route)
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
			walk(typ.Elem(), route, typ.Kind())
		case reflect.Struct:
			for field := range typ.Fields() {
				name, _, _ := strings.Cut(field.Tag.Get("toml"), ",")
				if !field.IsExported() || name == "" || name == "-" {
					continue
				}

				hop := routeHop{name: name, kind: via}
				next := append(append(floatRoute{}, route...), hop)
				walk(field.Type, next, reflect.Invalid)
			}
		default:
		}
	}

	walk(root, nil, reflect.Invalid)

	return routes
}
