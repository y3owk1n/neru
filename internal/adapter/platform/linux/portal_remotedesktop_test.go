//go:build linux

package linux

import (
	"testing"
)

// TestPortalSelectDevicesOptions_OmitsTheRestoreTokenWhenThereIsNothingToRestore
// matters because a strict portal refuses an empty token.
func TestPortalSelectDevicesOptions_OmitsTheRestoreTokenWhenThereIsNothingToRestore(
	t *testing.T,
) {
	options := portalSelectDevicesOptions("")

	if _, ok := options[portalRestoreTokenKey]; ok {
		t.Errorf("options carry a restore_token key with nothing to restore: %v", options)
	}
}

// TestPortalSelectDevicesOptions wants
// portalPersistUntilRevoked. Mode 1 lasts only while the daemon runs.
func TestPortalSelectDevicesOptions(t *testing.T) {
	options := portalSelectDevicesOptions(storedToken)

	types, isUint := options["types"].Value().(uint32)
	if !isUint {
		t.Fatalf("types option = %v, want a uint32", options["types"])
	}

	if types != portalDeviceKeyboard|portalDevicePointer {
		t.Errorf("types = %#b, want keyboard and pointer (%#b)",
			types, portalDeviceKeyboard|portalDevicePointer)
	}

	persist, isUint := options["persist_mode"].Value().(uint32)
	if !isUint {
		t.Fatalf("persist_mode option = %v, want a uint32", options["persist_mode"])
	}

	if persist != portalPersistUntilRevoked {
		t.Errorf("persist_mode = %d, want %d", persist, portalPersistUntilRevoked)
	}

	token, isString := options[portalRestoreTokenKey].Value().(string)
	if !isString || token != storedToken {
		t.Errorf("restore_token = %v, want the stored token", options[portalRestoreTokenKey])
	}
}
