package architecture_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/ipcschema"
)

// Clients generate types from the committed schema.
func TestIPCSchema_Generated(t *testing.T) {
	want, err := ipcschema.Render()
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	got, readErr := os.ReadFile(filepath.Join(findRepoRoot(t), ipcschema.Path))
	if readErr != nil {
		t.Fatalf("ReadFile(%s) error = %v; run `just genschema`", ipcschema.Path, readErr)
	}

	if string(got) != string(want) {
		t.Errorf("%s is out of date with the wire types; run `just genschema`", ipcschema.Path)
	}
}
