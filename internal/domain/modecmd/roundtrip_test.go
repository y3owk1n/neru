package modecmd_test

import (
	"reflect"
	"testing"

	"github.com/y3owk1n/neru/internal/domain/modecmd"
)

func TestRoundTrip_HandBuilt(t *testing.T) {
	t.Parallel()

	for name, testCase := range flagCases() {
		t.Run(string(name), func(t *testing.T) {
			t.Parallel()

			built := modecmd.Activation{Mode: testCase.mode}
			testCase.build(&built)

			parsed, err := modecmd.Parse(testCase.mode, modecmd.Render(built))
			if err != nil {
				t.Fatalf("Parse(Render(%+v)) error = %v", built, err)
			}

			if !reflect.DeepEqual(built, parsed) {
				t.Errorf("round trip changed the activation:\n want %+v\n  got %+v", built, parsed)
			}
		})
	}
}
