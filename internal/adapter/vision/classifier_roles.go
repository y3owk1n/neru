package vision

import (
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// classifierRoles holds, for one accessibility vocabulary, the native roles
// the heuristic classifier emits.
//
// Native because ports.ElementFilter.Roles holds clickable_roles already
// resolved to the platform's vocabulary (internal/domain/element/vocabulary.go).
// "AXButton" on Linux would match nothing.
//
// TestClassifierRolesFor_AskedVocabulary checks each name
// against the vocabulary.
type classifierRoles struct {
	Button     string
	Link       string
	StaticText string
	CheckBox   string
	Image      string
	// Generic is a detected region scoring below the generic clickable
	// threshold.
	Generic string
	// Unknown is for a degenerate region, which is a caller bug.
	Unknown string
}

// One table per vocabulary, so a missing one reads as a bug.
var (
	axClassifierRoles = classifierRoles{
		Button:     "AXButton",
		Link:       "AXLink",
		StaticText: "AXStaticText",
		CheckBox:   "AXCheckBox",
		Image:      "AXImage",
		Generic:    "AXGenericElement",
		Unknown:    "AXUnknown",
	}

	// AT-SPI role names as Accessible.GetRoleName returns them. "static" is
	// plain text that is neither editable nor a label, which is all OCR can
	// claim.
	atspiClassifierRoles = classifierRoles{
		Button:     "push button",
		Link:       "link",
		StaticText: "static",
		CheckBox:   "check box",
		Image:      "image",
		Generic:    "unknown",
		Unknown:    "unknown",
	}

	// UI Automation programmatic control-type names.
	uiaClassifierRoles = classifierRoles{
		Button:     "Button",
		Link:       "Hyperlink",
		StaticText: "Text",
		CheckBox:   "CheckBox",
		Image:      "Image",
		Generic:    "Custom",
		Unknown:    "Custom",
	}
)

// classifierRolesByVocabulary is the lookup the classifier is built from.
var classifierRolesByVocabulary = map[element.NativeVocabulary]classifierRoles{
	element.VocabularyAX:    axClassifierRoles,
	element.VocabularyATSPI: atspiClassifierRoles,
	element.VocabularyUIA:   uiaClassifierRoles,
}

// classifierRolesFor returns the role names for vocab. The second result is
// false for a vocabulary with no table.
func classifierRolesFor(vocab element.NativeVocabulary) (classifierRoles, bool) {
	roles, ok := classifierRolesByVocabulary[vocab]

	return roles, ok
}

// currentClassifierRoles returns the role names for the running platform. The
// macOS fallback is unreachable, since adapter_other.go refuses before any
// classifier is built.
func currentClassifierRoles() classifierRoles {
	vocab, hasVocabulary := element.CurrentVocabulary()
	if !hasVocabulary {
		return axClassifierRoles
	}

	roles, hasRoles := classifierRolesFor(vocab)
	if !hasRoles {
		return axClassifierRoles
	}

	return roles
}
