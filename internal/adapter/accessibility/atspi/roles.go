//go:build linux

package atspi

import (
	"context"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// atspiRoleNames lists AT-SPI role names in AtspiRole order, so the index is
// the id the Collection.GetMatches bitfield needs. Names are GEnum nicks with
// spaces for hyphens, as GetRoleName returns. The list stops at
// ATSPI_ROLE_SWITCH, and later roles use the walk. Adding or removing a line
// shifts later ids. TestAtspiRoleNameToIDAnchors tests them.
var atspiRoleNames = []string{
	"invalid",
	"accelerator label",
	"alert",
	"animation",
	"arrow",
	"calendar",
	"canvas",
	"check box",
	"check menu item",
	"color chooser",
	"column header",
	"combo box",
	"date editor",
	"desktop icon",
	"desktop frame",
	"dial",
	"dialog",
	"directory pane",
	"drawing area",
	"file chooser",
	"filler",
	"focus traversable",
	"font chooser",
	atspiRoleFrame,
	"glass pane",
	"html container",
	"icon",
	"image",
	"internal frame",
	"label",
	"layered pane",
	"list",
	"list item",
	"menu",
	"menu bar",
	"menu item",
	"option pane",
	"page tab",
	"page tab list",
	"panel",
	"password text",
	"popup menu",
	"progress bar",
	atspiRolePushButton,
	"radio button",
	"radio menu item",
	"root pane",
	"row header",
	"scroll bar",
	"scroll pane",
	"separator",
	"slider",
	"spin button",
	"split pane",
	"status bar",
	"table",
	"table cell",
	"table column header",
	"table row header",
	"tearoff menu item",
	"terminal",
	"text",
	"toggle button",
	"tool bar",
	"tool tip",
	"tree",
	"tree table",
	"unknown",
	"viewport",
	"window",
	"extended",
	"header",
	"footer",
	"paragraph",
	"ruler",
	"application",
	"autocomplete",
	"editbar",
	"embedded",
	"entry",
	"chart",
	"caption",
	"document frame",
	"heading",
	"page",
	"section",
	"redundant object",
	"form",
	"link",
	"input method window",
	"table row",
	"tree item",
	"document spreadsheet",
	"document presentation",
	"document text",
	"document web",
	"document email",
	"comment",
	"list box",
	"grouping",
	"image map",
	"notification",
	"info bar",
	"level bar",
	"title bar",
	"block quote",
	"audio",
	"video",
	"definition",
	"article",
	"landmark",
	"log",
	"marquee",
	"math",
	"rating",
	"timer",
	"static",
	"math fraction",
	"math root",
	"subscript",
	"superscript",
	"description list",
	"description term",
	"description value",
	"footnote",
	"content deletion",
	"content insertion",
	"mark",
	"suggestion",
	atspiRolePushButtonMenu,
	"switch",
}

// atspiRoleNameAliases map other spellings onto the canonical name. Id 43 is
// ATSPI_ROLE_BUTTON now and was ATSPI_ROLE_PUSH_BUTTON ("push button"), so
// both work. "menu button" is the name users try for "push button menu".
var atspiRoleNameAliases = map[string]string{
	"button":      atspiRolePushButton,
	"menu button": atspiRolePushButtonMenu,
}

// atspiRoleNameToID maps names and aliases to ids.
var atspiRoleNameToID = func() map[string]int32 {
	ids := make(map[string]int32, len(atspiRoleNames)+len(atspiRoleNameAliases))

	for index, name := range atspiRoleNames {
		ids[name] = int32(index)
	}

	for alias, canonical := range atspiRoleNameAliases {
		if id, ok := ids[canonical]; ok {
			ids[alias] = id
		}
	}

	return ids
}()

// defaultClickableRoles is the default role list in AT-SPI names, used when
// the caller passes no roles.
var defaultClickableRoles = func() map[string]struct{} {
	resolution := element.ResolveRoles(element.DefaultClickableRoles, "linux")

	set := make(map[string]struct{}, len(resolution.Native))
	for _, native := range resolution.Native {
		set[strings.ToLower(native)] = struct{}{}
	}

	return set
}()

// The two roles effectiveRole tells apart by state.
const (
	atspiRoleEntry = "entry"
	atspiRoleText  = "text"
)

// effectiveRole returns the role to match and report. GTK 3 reports entries as
// text, so EDITABLE text becomes an entry (text_field, text_area). Read only
// text stays text (static_text).
func effectiveRole(roleName string, states []uint32) string {
	if roleName == atspiRoleText && atspiStateBit(states, atspiStateEditable) {
		return atspiRoleEntry
	}

	return roleName
}

// candidateRole reports whether roleName can end up in roles after
// effectiveRole.
func candidateRole(roleName string, roles map[string]struct{}) bool {
	if _, ok := roles[roleName]; ok {
		return true
	}

	_, wantsEntry := roles[atspiRoleEntry]

	return wantsEntry && roleName == atspiRoleText
}

// deriveTargetRoleIDs returns AtspiRole ids for roles so Collection matches
// the walk. Entries also fetch text, since effectiveRole may make it an entry.
// Unknown names are skipped.
func deriveTargetRoleIDs(roleSet map[string]struct{}) []int32 {
	var ids []int32

	seen := make(map[int32]struct{})

	names := make([]string, 0, len(roleSet)+1)
	for roleName := range roleSet {
		names = append(names, roleName)
	}

	if _, ok := roleSet[atspiRoleEntry]; ok {
		names = append(names, atspiRoleText)
	}

	for _, roleName := range names {
		roleID, ok := atspiRoleNameToID[roleName]
		if !ok {
			continue
		}

		if _, dup := seen[roleID]; dup {
			continue
		}

		seen[roleID] = struct{}{}

		ids = append(ids, roleID)
	}

	return ids
}

// roleBitfield packs AtspiRole ids into libatspi's 5 word bitfield.
func roleBitfield(ids []int32) []int32 {
	words := make([]int32, atspiRoleWords)

	for _, roleID := range ids {
		if roleID < 0 {
			continue
		}

		word := roleID / atspiBitsPerWord
		if int(word) < len(words) {
			words[word] |= 1 << uint(roleID%atspiBitsPerWord)
		}
	}

	return words
}

// isWindowRole reports whether role is a top level window.
func isWindowRole(role string) bool {
	return role == atspiRoleFrame || role == "window" || role == "dialog"
}

// roleName returns the unlocalized AT-SPI role name, such as "push button".
func (c *Client) roleName(ctx context.Context, conn *dbus.Conn, ref accRef) string {
	callCtx, cancel := context.WithTimeout(ctx, atspiCallTimeout)
	defer cancel()

	var name string

	err := conn.Object(ref.Name, ref.Path).
		CallWithContext(callCtx, atspiAccessibleIfc+".GetRoleName", 0).Store(&name)
	if err != nil {
		c.noteCallErr(ctx, err)

		return ""
	}

	return name
}

// rolesSet turns roles into a lowercase set, or the defaults if empty.
func rolesSet(roles []string) map[string]struct{} {
	if len(roles) == 0 {
		return defaultClickableRoles
	}

	set := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		if trimmed := strings.TrimSpace(r); trimmed != "" {
			set[strings.ToLower(trimmed)] = struct{}{}
		}
	}

	if len(set) == 0 {
		return defaultClickableRoles
	}

	return set
}
