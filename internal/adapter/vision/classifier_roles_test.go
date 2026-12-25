package vision

import (
	"reflect"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// The classifier returns native role names because ports.ElementFilter.Roles
// holds roles already resolved to the platform vocabulary. "AXButton" matches
// nothing on Linux.

// classifiableRoles pairs each classifierRoles field with its semantic role.
// Generic and Unknown are left out because users can't write them.
var classifiableRoles = []struct {
	field    string
	semantic element.SemanticRole
	name     func(classifierRoles) string
}{
	{"Button", element.SemanticButton, func(r classifierRoles) string { return r.Button }},
	{"Link", element.SemanticLink, func(r classifierRoles) string { return r.Link }},
	{"CheckBox", element.SemanticCheckbox, func(r classifierRoles) string { return r.CheckBox }},
	{"Image", element.SemanticImage, func(r classifierRoles) string { return r.Image }},
	{
		"StaticText",
		element.SemanticStaticText,
		func(r classifierRoles) string { return r.StaticText },
	},
}

func TestClassifierRolesFor_EveryVocabulary(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		vocab, hasVocabulary := element.VocabularyForGOOS(goos)
		if !hasVocabulary {
			t.Fatalf("%s reports no accessibility vocabulary", goos)
		}

		roles, hasRoles := classifierRolesFor(vocab)
		if !hasRoles {
			t.Errorf("no classifier role set for vocabulary %q (%s)", vocab, goos)

			continue
		}

		value := reflect.ValueOf(roles)
		for i := range value.NumField() {
			if value.Field(i).String() == "" {
				t.Errorf("%s classifier roles leave %s empty",
					vocab, value.Type().Field(i).Name)
			}
		}
	}
}

func TestClassifierRolesFor_AskedVocabulary(t *testing.T) {
	vocabularies := []element.NativeVocabulary{
		element.VocabularyAX,
		element.VocabularyATSPI,
		element.VocabularyUIA,
	}

	for _, vocab := range vocabularies {
		roles, found := classifierRolesFor(vocab)
		if !found {
			t.Errorf("no classifier role set for vocabulary %q", vocab)

			continue
		}

		for _, subject := range classifiableRoles {
			t.Run(string(vocab)+"/"+subject.field, func(t *testing.T) {
				mapping, known := element.LookupSemantic(subject.semantic)
				if !known {
					t.Fatalf("semantic role %q is not in the vocabulary", subject.semantic)
				}

				native := mapping.Native(vocab)

				got := subject.name(roles)
				if !slices.Contains(native, got) {
					t.Errorf("classifier emits %q for %s, which %q does not expand to (%v)",
						got, subject.field, subject.semantic, native)
				}
			})
		}
	}
}
