package ports_test

import (
	"reflect"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

func TestPlatformCapabilities_AllFields(t *testing.T) {
	registered := make(map[string]ports.CapabilityKey)

	for _, entry := range (ports.PlatformCapabilities{}).Entries() {
		if entry.Key == "" {
			t.Errorf("entry for field %q has an empty Key", entry.Field)
		}

		if previous, seen := registered[entry.Field]; seen {
			t.Errorf(
				"field %s is registered twice (keys %q and %q)",
				entry.Field,
				previous,
				entry.Key,
			)
		}

		registered[entry.Field] = entry.Key
	}

	featureType := reflect.TypeFor[ports.FeatureCapability]()

	for field := range reflect.TypeFor[ports.PlatformCapabilities]().Fields() {
		if field.Type != featureType {
			continue
		}

		if _, ok := registered[field.Name]; !ok {
			t.Errorf(
				"PlatformCapabilities.%s is not in Entries(); add it there so "+
					"`neru doctor` and the IPC info response report it",
				field.Name,
			)
		}

		delete(registered, field.Name)
	}

	for field, key := range registered {
		t.Errorf("Entries() reports field %q (key %q) that PlatformCapabilities does not have",
			field, key)
	}
}

func TestPlatformCapabilities_UniqueKeys(t *testing.T) {
	seen := make(map[ports.CapabilityKey]string)

	for _, entry := range (ports.PlatformCapabilities{}).Entries() {
		if previous, duplicate := seen[entry.Key]; duplicate {
			t.Errorf(
				"capability key %q is used by both %s and %s",
				entry.Key,
				previous,
				entry.Field,
			)
		}

		seen[entry.Key] = entry.Field
	}
}

func TestPlatformCapabilities_FieldMatch(t *testing.T) {
	featureType := reflect.TypeFor[ports.FeatureCapability]()

	for field := range reflect.TypeFor[ports.PlatformCapabilities]().Fields() {
		if field.Type != featureType {
			continue
		}

		// Mark one field, then check that only its entry has the mark.
		probe := ports.PlatformCapabilities{}
		marker := ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "probe:" + field.Name,
		}

		reflect.ValueOf(&probe).Elem().FieldByIndex(field.Index).Set(reflect.ValueOf(marker))

		for _, entry := range probe.Entries() {
			wantDetail := ""
			if entry.Field == field.Name {
				wantDetail = marker.Detail
			}

			if entry.Detail != wantDetail {
				t.Errorf(
					"entry %q (field %s) has Detail %q, want %q when %s is set",
					entry.Key,
					entry.Field,
					entry.Detail,
					wantDetail,
					field.Name,
				)
			}
		}
	}
}
