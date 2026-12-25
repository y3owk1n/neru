//go:build darwin

package darwin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../../../platform/darwin/accessibility.h"
#include <stdlib.h>
*/
import "C"

import (
	"image"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// subroleSecureTextField is the AXSubrole of a password field.
const subroleSecureTextField = "AXSecureTextField"

// Element is a UI element in the macOS accessibility tree. It holds a +1
// retained AXUIElementRef. Every Element this package returns needs exactly one
// Release (or ReleaseAll), including ones a walk enqueues but never uses. ARC
// doesn't manage AX refs. See internal/adapter/platform/darwin/accessibility.h.
type Element struct {
	ref unsafe.Pointer
}

// liveElements counts unreleased Elements, for the leak integration test.
var liveElements atomic.Int64

// newElement wraps a +1 retained AXUIElementRef. All construction goes through
// here to keep LiveElementCount accurate.
func newElement(ref unsafe.Pointer) *Element {
	liveElements.Add(1)

	return &Element{ref: ref}
}

// LiveElementCount reports how many Elements are unreleased. Test support.
func LiveElementCount() int64 {
	return liveElements.Load()
}

var (
	clickableRoles   = make(map[string]struct{})
	clickableRolesMu sync.RWMutex
)

var (
	errSetFocusNil = derrors.New(
		derrors.CodeAccessibilityFailed,
		"cannot set focus: element reference is nil",
	)
	errSetFocusFailed = derrors.New(
		derrors.CodeAccessibilityFailed,
		"failed to set focus on element",
	)
	errGetChildrenNil = derrors.New(
		derrors.CodeAccessibilityFailed,
		"cannot get children: element reference is nil",
	)
	errGetAttributeNil = derrors.New(
		derrors.CodeAccessibilityFailed,
		"cannot get attribute: element reference is nil",
	)
	errGetInfoNil    = derrors.New(derrors.CodeAccessibilityFailed, "element reference is nil")
	errGetInfoFailed = derrors.New(
		derrors.CodeAccessibilityFailed,
		"failed to retrieve element info from accessibility API",
	)
)

// SetClickableRoles configures which accessibility roles are treated as clickable.
func SetClickableRoles(roles []string, _ *zap.Logger) {
	clickableRolesMu.Lock()
	defer clickableRolesMu.Unlock()

	clickableRoles = make(map[string]struct{}, len(roles))
	for _, role := range roles {
		trimmed := strings.TrimSpace(role)
		if trimmed == "" {
			continue
		}
		clickableRoles[trimmed] = struct{}{}
	}
}

// ClickableRoles returns the configured clickable roles.
func ClickableRoles() []string {
	clickableRolesMu.RLock()
	defer clickableRolesMu.RUnlock()

	roles := make([]string, 0, len(clickableRoles))
	for role := range clickableRoles {
		roles = append(roles, role)
	}
	sort.Strings(roles)

	return roles
}

// ElementInfo contains metadata and positioning information for a UI element.
type ElementInfo struct {
	position        image.Point
	size            image.Point
	title           string
	description     string
	value           string
	identifier      string
	searchText      string
	role            string
	subrole         string
	roleDescription string
	isEnabled       bool
	hasEnabledAttr  bool
	isFocused       bool
	isHidden        bool
	isVisible       bool
	pid             int
}

// NewElementInfo builds an ElementInfo from attribute values, so the shell's
// menu bar filters can be tested without a live tree.
func NewElementInfo(role, subrole, title string, frame image.Rectangle) ElementInfo {
	return ElementInfo{
		role:     role,
		subrole:  subrole,
		title:    title,
		position: frame.Min,
		size:     frame.Size(),
	}
}

// Position returns the element position.
func (ei *ElementInfo) Position() image.Point {
	return ei.position
}

// Size returns the element size.
func (ei *ElementInfo) Size() image.Point {
	return ei.size
}

// Title returns the element title.
func (ei *ElementInfo) Title() string {
	return ei.title
}

// Description returns the element description.
func (ei *ElementInfo) Description() string {
	return ei.description
}

// Value returns the element value.
func (ei *ElementInfo) Value() string {
	return ei.value
}

// Identifier returns the element identifier.
func (ei *ElementInfo) Identifier() string {
	return ei.identifier
}

// SearchText returns extra searchable text collected from descendant elements.
func (ei *ElementInfo) SearchText() string {
	return ei.searchText
}

// Role returns the element role.
func (ei *ElementInfo) Role() string {
	return ei.role
}

// Subrole returns the element subrole.
func (ei *ElementInfo) Subrole() string {
	return ei.subrole
}

// RoleDescription returns the element role description.
func (ei *ElementInfo) RoleDescription() string {
	return ei.roleDescription
}

// IsEnabled returns whether the element is enabled.
func (ei *ElementInfo) IsEnabled() bool {
	return ei.isEnabled
}

// IsFocused returns whether the element is focused.
func (ei *ElementInfo) IsFocused() bool {
	return ei.isFocused
}

// IsHidden returns AXHidden, set for CSS visibility:hidden or an offscreen
// menu.
func (ei *ElementInfo) IsHidden() bool {
	return ei.isHidden
}

// IsVisible returns AXVisible, true when the attribute is unsupported.
func (ei *ElementInfo) IsVisible() bool {
	return ei.isVisible
}

// PID returns the process ID.
func (ei *ElementInfo) PID() int {
	return ei.pid
}

// matchesRoleFilter reports whether the role or subrole is in allowed. AppKit
// puts some names in AXSubrole (element.AXSubroleNames). A search field is
// AXTextField with subrole AXSearchField, and a SwiftUI toggle is AXCheckBox
// with AXSwitch.
func (ei *ElementInfo) matchesRoleFilter(allowed map[string]struct{}) bool {
	if _, ok := allowed[ei.role]; ok {
		return true
	}

	if ei.subrole == "" {
		return false
	}

	_, ok := allowed[ei.subrole]

	return ok
}

// CheckAccessibilityPermissions reports whether Neru has accessibility
// permission.
func CheckAccessibilityPermissions() bool {
	result := C.NeruCheckAccessibilityPermissions()

	return result == 1
}

// FocusedApplication returns the currently focused application element.
func FocusedApplication() *Element {
	ref := C.NeruGetFocusedApplication()
	if ref == nil {
		return nil
	}

	return newElement(ref)
}

// ApplicationByBundleID returns the application element for bundleID.
func ApplicationByBundleID(bundleID string) *Element {
	cBundle := C.CString(bundleID)
	defer C.free(unsafe.Pointer(cBundle))

	ref := C.NeruGetApplicationByBundleId(cBundle)
	if ref == nil {
		return nil
	}

	return newElement(ref)
}

// Info retrieves metadata and positioning information for the element.
func (e *Element) Info() (*ElementInfo, error) {
	if e.ref == nil {
		return nil, errGetInfoNil
	}

	cInfo := C.NeruGetElementInfo(e.ref)
	if cInfo == nil {
		return nil, errGetInfoFailed
	}
	defer C.NeruFreeElementInfo(cInfo)

	info := &ElementInfo{
		position: image.Point{
			X: int(cInfo.position.x),
			Y: int(cInfo.position.y),
		},
		size: image.Point{
			X: int(cInfo.size.width),
			Y: int(cInfo.size.height),
		},
		isEnabled:      bool(cInfo.isEnabled),
		hasEnabledAttr: bool(cInfo.hasEnabledAttribute),
		isFocused:      bool(cInfo.isFocused),
		isHidden:       bool(cInfo.isHidden),
		isVisible:      bool(cInfo.isVisible),
		pid:            int(cInfo.pid),
	}

	if cInfo.title != nil {
		info.title = C.GoString(cInfo.title)
	}
	if cInfo.description != nil {
		info.description = C.GoString(cInfo.description)
	}
	if cInfo.value != nil {
		info.value = C.GoString(cInfo.value)
	}
	if cInfo.identifier != nil {
		info.identifier = C.GoString(cInfo.identifier)
	}
	if cInfo.role != nil {
		info.role = C.GoString(cInfo.role)
	}
	if cInfo.subrole != nil {
		info.subrole = C.GoString(cInfo.subrole)
	}
	if cInfo.roleDescription != nil {
		info.roleDescription = C.GoString(cInfo.roleDescription)
	}

	// Drop password values so copy_text and `neru query hints` never see them.
	if info.subrole == subroleSecureTextField {
		info.value = ""
	}

	return info, nil
}

// Children returns the element's children. For a list, table or outline it
// asks for visible rows, then visible children (Finder's column view), then all
// children, since reading offscreen rows is a wasted round trip.
func (e *Element) Children(role string) ([]*Element, error) {
	if e.ref == nil {
		return nil, errGetChildrenNil
	}

	var count C.int
	var rawChildren unsafe.Pointer

	switch role {
	case string(element.RoleList), string(element.RoleTable), string(element.RoleOutline):
		rawChildren = unsafe.Pointer(C.NeruGetVisibleRows(e.ref, &count))
		if rawChildren == nil || count == 0 {
			C.free(rawChildren)
			rawChildren = unsafe.Pointer(C.NeruGetVisibleChildren(e.ref, &count))
		}

		if rawChildren == nil || count == 0 {
			C.free(rawChildren)
			rawChildren = unsafe.Pointer(C.NeruGetChildren(e.ref, &count))
		}
	default:
		rawChildren = unsafe.Pointer(C.NeruGetChildren(e.ref, &count))
	}

	if rawChildren == nil || count == 0 {
		if rawChildren != nil {
			C.free(rawChildren)
		}

		return nil, nil
	}
	defer C.free(rawChildren)

	countInt := int(count)
	childSlice := (*[1 << 30]unsafe.Pointer)(rawChildren)[:countInt:countInt]
	children := make([]*Element, countInt)
	for i := range children {
		children[i] = newElement(childSlice[i])
	}

	return children, nil
}

// SetFocus sets focus to the element.
func (e *Element) SetFocus() error {
	if e.ref == nil {
		return errSetFocusNil
	}

	result := C.NeruSetFocus(e.ref)
	if result == 0 {
		return errSetFocusFailed
	}

	return nil
}

// Attribute gets a custom attribute value.
func (e *Element) Attribute(name string) (string, error) {
	if e.ref == nil {
		return "", errGetAttributeNil
	}

	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))

	cValue := C.NeruGetElementAttribute(e.ref, cName)
	if cValue == nil {
		return "", derrors.Newf(
			derrors.CodeAccessibilityFailed,
			"attribute %q not found on element",
			name,
		)
	}
	defer C.NeruFreeString(cValue)

	return C.GoString(cValue), nil
}

// Release releases the element reference.
func (e *Element) Release() {
	if e.ref != nil {
		C.NeruReleaseElement(e.ref)
		e.ref = nil
		liveElements.Add(-1)
	}
}

// ReleaseAll releases all elements in a slice.
func ReleaseAll(elements []*Element) {
	for _, element := range elements {
		if element != nil {
			element.Release()
		}
	}
}

// Hash returns the hash code of the underlying accessibility element.
func (e *Element) Hash() (uint64, error) {
	if e.ref == nil {
		return 0, derrors.New(derrors.CodeAccessibilityFailed, "element reference is nil")
	}

	hash := C.NeruGetElementHash(e.ref)

	return uint64(hash), nil
}

// Equal reports whether both elements refer to the same UI element. Clones
// share a ref, so a pointer compare skips the cgo call in most cache lookups.
func (e *Element) Equal(other *Element) bool {
	if e == nil && other == nil {
		return true
	}
	if e == nil || other == nil {
		return false
	}
	if e.ref == nil && other.ref == nil {
		return true
	}
	if e.ref == nil || other.ref == nil {
		return false
	}

	// Same ref, as with clones.
	if e.ref == other.ref {
		return true
	}

	result := C.NeruAreElementsEqual(e.ref, other.ref)

	return result == 1
}

// Clone retains the ref and returns a new Element for it.
func (e *Element) Clone() (*Element, error) {
	if e.ref == nil {
		return nil, derrors.New(derrors.CodeAccessibilityFailed, "element reference is nil")
	}

	C.NeruRetainElement(e.ref)

	return newElement(e.ref), nil
}

// FrontmostAndPopoverWindows returns the frontmost window plus the focused
// app's popovers in one native query.
func FrontmostAndPopoverWindows() ([]*Element, error) {
	var count C.int
	windows := C.NeruGetFrontmostAndPopoverWindows(&count)
	if windows == nil || count == 0 {
		if windows != nil {
			C.free(unsafe.Pointer(windows))
		}

		return []*Element{}, nil
	}
	defer C.free(unsafe.Pointer(windows))

	countInt := int(count)
	windowSlice := (*[1 << 30]unsafe.Pointer)(unsafe.Pointer(windows))[:countInt:countInt]
	result := make([]*Element, countInt)

	for index := range result {
		result[index] = newElement(windowSlice[index])
	}

	return result, nil
}

// FrontmostWindow returns the frontmost window.
func FrontmostWindow() *Element {
	ref := C.NeruGetFrontmostWindow()
	if ref == nil {
		return nil
	}

	return newElement(ref)
}

// MenuBar returns the menu bar element for the given application element.
func (e *Element) MenuBar() *Element {
	if e.ref == nil {
		return nil
	}
	ref := C.NeruGetMenuBar(e.ref)
	if ref == nil {
		return nil
	}

	return newElement(ref)
}

// ApplicationName returns the application name.
func (e *Element) ApplicationName() string {
	if e.ref == nil {
		return ""
	}

	cName := C.NeruGetApplicationName(e.ref)
	if cName == nil {
		return ""
	}
	defer C.NeruFreeString(cName)

	return C.GoString(cName)
}

// BundleIdentifier returns the bundle identifier.
func (e *Element) BundleIdentifier() string {
	if e.ref == nil {
		return ""
	}

	cBundleID := C.NeruGetBundleIdentifier(e.ref)
	if cBundleID == nil {
		return ""
	}
	defer C.NeruFreeString(cBundleID)

	return C.GoString(cBundleID)
}

// ScrollBounds returns the scroll area bounds.
func (e *Element) ScrollBounds() image.Rectangle {
	if e.ref == nil {
		return image.Rectangle{}
	}

	rect := C.NeruGetScrollBounds(e.ref)

	return image.Rectangle{
		Min: image.Point{
			X: int(rect.origin.x),
			Y: int(rect.origin.y),
		},
		Max: image.Point{
			X: int(rect.origin.x + rect.size.width),
			Y: int(rect.origin.y + rect.size.height),
		},
	}
}

// IsClickable checks if the element is clickable.
func (e *Element) IsClickable(
	info *ElementInfo,
	allowedRoles map[string]struct{},
	settingsSource ax.SettingsSource,
	ignoreClickableCheck bool,
) bool {
	if e.ref == nil {
		return false
	}

	if info == nil {
		var infoErr error
		info, infoErr = e.Info()
		if infoErr != nil {
			return false
		}
	}

	// Subroles count too. See ElementInfo.matchesRoleFilter.
	var isRoleAllowed bool
	if len(allowedRoles) > 0 {
		isRoleAllowed = info.matchesRoleFilter(allowedRoles)
	} else {
		clickableRolesMu.RLock()
		isRoleAllowed = info.matchesRoleFilter(clickableRoles)
		clickableRolesMu.RUnlock()
	}

	// The flag skips the press action, hidden and hit tests, never the role
	// filter.
	if ignoreClickableCheck {
		return isRoleAllowed
	}

	if isRoleAllowed {
		// NeruHasClickAction checks, in order:
		// 1. AXHidden and AXVisible (quick reject)
		// 2. Action names, only for disabled elements or container roles
		// 3. Hit test visibility, the final gate
		cRole := C.CString(info.Role())

		defer C.free(unsafe.Pointer(cRole))

		centerX := C.double(info.Position().X + info.Size().X/2)
		centerY := C.double(info.Position().Y + info.Size().Y/2)

		// Per app override, then global. visible_check_enabled defaults to false.
		skipVisCheck := !resolveVisibleCheckEnabled(info.PID(), settingsSource)

		isWidget := strings.HasPrefix(info.Identifier(), "widget-local:")

		result := C.NeruHasClickAction(
			e.ref,
			C.bool(skipVisCheck),
			C.bool(info.isHidden),
			C.bool(info.isVisible),
			C.bool(info.isEnabled),
			C.bool(info.hasEnabledAttr),
			cRole,
			C.bool(isWidget),
			centerX,
			centerY,
		)

		return result == 1
	}

	return false
}

// maxCachedPIDs is the size at which the PID caches are emptied. Entries for
// exited processes are never removed one by one.
const maxCachedPIDs = 256

// pidBundleCache maps a PID to its bundle ID to save Cocoa lookups. Failed
// lookups aren't cached, so a reused PID is queried again.
var (
	pidBundleCache       = map[int]string{}
	pidVisibleCheckCache = map[int]bool{}
	lastSettings         ax.Settings
	pidBundleCacheMu     sync.RWMutex
)

// resolveVisibleCheckEnabled reports whether the visibility hit test runs for
// pid's app.
func resolveVisibleCheckEnabled(pid int, settingsSource ax.SettingsSource) bool {
	var cfg ax.Settings
	if settingsSource != nil {
		cfg = settingsSource()
	}

	pidBundleCacheMu.Lock()
	if cfg != lastSettings || len(pidBundleCache) >= maxCachedPIDs {
		pidVisibleCheckCache = make(map[int]bool)
		pidBundleCache = make(map[int]string)
		lastSettings = cfg
	}
	enabled, ok := pidVisibleCheckCache[pid]
	pidBundleCacheMu.Unlock()

	if ok {
		return enabled
	}

	pidBundleCacheMu.RLock()
	bundleID, hasBundle := pidBundleCache[pid]
	pidBundleCacheMu.RUnlock()

	if !hasBundle {
		cBundleID := C.NeruGetBundleIDForPID(C.int(pid))
		if cBundleID == nil {
			return false
		}

		bundleID = C.GoString(cBundleID)
		C.NeruFreeString(cBundleID)

		pidBundleCacheMu.Lock()
		pidBundleCache[pid] = bundleID
		pidBundleCacheMu.Unlock()
	}

	if bundleID == "" || cfg == nil {
		return false
	}

	res := cfg.ShouldEnableVisibleCheckForApp(bundleID)

	pidBundleCacheMu.Lock()
	if cfg == lastSettings {
		pidVisibleCheckCache[pid] = res
	}
	pidBundleCacheMu.Unlock()

	return res
}

// IsMissionControlActive checks if Mission Control is currently active.
func IsMissionControlActive() bool {
	result := C.NeruIsMissionControlActive()

	return bool(result)
}

var (
	detectBundleMu    sync.RWMutex
	detectBundleCache = map[string]string{}
)

// DetectBundleType returns the app type for bundleID: "electron", "chromium",
// "firefox", "webkit", or "". Cached per bundle ID.
func DetectBundleType(bundleID string) string {
	detectBundleMu.RLock()
	cached, ok := detectBundleCache[bundleID]
	detectBundleMu.RUnlock()
	if ok {
		return cached
	}

	cBundleID := C.CString(bundleID)
	defer C.free(unsafe.Pointer(cBundleID))

	result := C.NeruDetectBundleType(cBundleID)
	typ := ""
	if result != nil {
		typ = C.GoString(result)
		C.NeruFreeString(result)
	}

	detectBundleMu.Lock()
	detectBundleCache[bundleID] = typ
	detectBundleMu.Unlock()

	return typ
}
