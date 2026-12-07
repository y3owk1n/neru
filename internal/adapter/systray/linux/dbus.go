//go:build linux

package linux

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	_ "image/png" // PNG decoder for tray-icon pixmap conversion
	"sync"

	"github.com/godbus/dbus/v5"
)

// org.kde.StatusNotifierItem and com.canonical.dbusmenu over godbus, so the
// tray needs no GTK.
//
// Sentinel errors for the property interfaces. godbus turns them into D-Bus
// error replies.
var (
	errUnknownInterface = errors.New("unknown interface")
	errUnknownProperty  = errors.New("unknown property")
	errReadOnly         = errors.New("properties are read-only")
	errCannotOwnSNIName = errors.New("could not own StatusNotifierItem bus name")
)

const (
	// dbusmenuVersion is the com.canonical.dbusmenu protocol version we serve.
	dbusmenuVersion int32 = 2
	// bytesPerPixel is the ARGB32 stride used when packing the tray icon pixmap.
	bytesPerPixel = 4
	// propStatus is the "Status" property name shared by the SNI and dbusmenu
	// property interfaces.
	propStatus = "Status"
)

// pixmap is one SNI IconPixmap entry, a(iiay): width, height, and ARGB32
// pixels in network byte order.
type pixmap struct {
	W    int
	H    int
	Data []byte
}

// toolTip matches the SNI ToolTip signature (sa(iiay)ss): icon name, pixmaps,
// title, description. IconName stays empty since we ship pixmaps only.
type toolTip struct {
	IconName string
	Pixmaps  []pixmap
	Title    string
	Desc     string
}

// sniServer implements org.kde.StatusNotifierItem on the tray object path.
// Activate and SecondaryActivate do nothing since the host opens the menu
// object on click.
type sniServer struct {
	mu sync.Mutex

	id       string
	category string
	status   string
	title    string
	iconName string
	iconPix  []pixmap
	tip      toolTip
	menuPath dbus.ObjectPath
}

func (s *sniServer) Get(iface, prop string) (dbus.Variant, *dbus.Error) {
	if iface != "org.kde.StatusNotifierItem" {
		return dbus.Variant{}, dbus.NewError(
			"org.freedesktop.DBus.Error.UnknownInterface",
			[]any{errUnknownInterface.Error()},
		)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	switch prop {
	case "Id":
		return dbus.MakeVariant(s.id), nil
	case "Category":
		return dbus.MakeVariant(s.category), nil
	case propStatus:
		return dbus.MakeVariant(s.status), nil
	case "Title":
		return dbus.MakeVariant(s.title), nil
	case "IconName":
		return dbus.MakeVariant(s.iconName), nil
	case "IconPixmap":
		return dbus.MakeVariant(s.iconPix), nil
	case "ToolTip":
		return dbus.MakeVariant(s.tip), nil
	case "Menu":
		return dbus.MakeVariant(s.menuPath), nil
	case "ItemIsMenu":
		return dbus.MakeVariant(true), nil
	default:
		return dbus.Variant{}, dbus.NewError(
			"org.freedesktop.DBus.Properties.Error.UnknownProperty",
			[]any{errUnknownProperty.Error()},
		)
	}
}

func (s *sniServer) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != "org.kde.StatusNotifierItem" {
		return nil, dbus.NewError(
			"org.freedesktop.DBus.Error.UnknownInterface",
			[]any{errUnknownInterface.Error()},
		)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return map[string]dbus.Variant{
		"Id":         dbus.MakeVariant(s.id),
		"Category":   dbus.MakeVariant(s.category),
		propStatus:   dbus.MakeVariant(s.status),
		"Title":      dbus.MakeVariant(s.title),
		"IconName":   dbus.MakeVariant(s.iconName),
		"IconPixmap": dbus.MakeVariant(s.iconPix),
		"ToolTip":    dbus.MakeVariant(s.tip),
		"Menu":       dbus.MakeVariant(s.menuPath),
		"ItemIsMenu": dbus.MakeVariant(true),
	}, nil
}

func (s *sniServer) Set(iface, prop string, val dbus.Variant) *dbus.Error {
	return dbus.NewError(
		"org.freedesktop.DBus.Properties.Error.ReadOnly",
		[]any{errReadOnly.Error()},
	)
}

func (s *sniServer) Activate(x, y int32) *dbus.Error                    { return nil }
func (s *sniServer) SecondaryActivate(x, y int32) *dbus.Error           { return nil }
func (s *sniServer) Scroll(delta int32, orientation string) *dbus.Error { return nil }

// menuNode is the dbusmenu layout tuple (ia{sv}av): id, properties, and
// children as variants of the same tuple. Field order sets the signature.
type menuNode struct {
	ID       int
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

// menuServer implements com.canonical.dbusmenu on the menu object path,
// serving the menuItems map from systray.go.
type menuServer struct {
	mu       sync.Mutex
	revision uint32
}

func (m *menuServer) GetLayout(
	parentID int32,
	recursionDepth int32,
	propertyNames []string,
) (uint32, menuNode, *dbus.Error) {
	m.mu.Lock()
	rev := m.revision
	m.mu.Unlock()

	menuItemsLock.RLock()
	defer menuItemsLock.RUnlock()

	node := buildMenuNodeLocked(int(parentID), int(recursionDepth), propertyNames)

	return rev, node, nil
}

func (m *menuServer) GetGroupProperties(ids []int32, propertyNames []string) ([]struct {
	ID    int32
	Props map[string]dbus.Variant
}, *dbus.Error,
) {
	menuItemsLock.RLock()
	defer menuItemsLock.RUnlock()

	out := make([]struct {
		ID    int32
		Props map[string]dbus.Variant
	}, 0, len(ids))

	for _, itemID := range ids {
		item, ok := menuItems[int(itemID)]
		if !ok {
			continue
		}

		out = append(out, struct {
			ID    int32
			Props map[string]dbus.Variant
		}{
			ID:    itemID,
			Props: item.props(propertyNames),
		})
	}

	return out, nil
}

func (m *menuServer) GetProperty(itemID int32, name string) (dbus.Variant, *dbus.Error) {
	menuItemsLock.RLock()
	defer menuItemsLock.RUnlock()

	item, ok := menuItems[int(itemID)]
	if !ok {
		return dbus.Variant{}, dbus.NewError(
			"com.canonical.dbusmenu.NoSuchItem",
			[]any{"no such item"},
		)
	}

	props := item.props([]string{name})

	if v, ok := props[name]; ok {
		return v, nil
	}

	return dbus.Variant{}, dbus.NewError(
		"com.canonical.dbusmenu.NoSuchProperty",
		[]any{"no such property"},
	)
}

func (m *menuServer) Event(
	itemID int32,
	eventID string,
	data dbus.Variant,
	timestamp uint32,
) *dbus.Error {
	if eventID != "clicked" {
		return nil
	}

	item, ok := menuItemByID(int(itemID))
	if !ok {
		return nil
	}

	sendClicked(item)

	return nil
}

func (m *menuServer) EventGroup(events []struct {
	ID      int32
	EventID string
	Data    dbus.Variant
	Time    uint32
},
) ([]int32, *dbus.Error) {
	changed := make([]int32, 0, len(events))

	for _, evt := range events {
		if evt.EventID != "clicked" {
			continue
		}

		item, ok := menuItemByID(int(evt.ID))
		if !ok {
			continue
		}

		if sendClicked(item) {
			changed = append(changed, evt.ID)
		}
	}

	return changed, nil
}

func (m *menuServer) AboutToShow(itemID int32) (bool, *dbus.Error) {
	return false, nil
}

func (m *menuServer) AboutToShowGroup(ids []int32) ([]struct {
	ID          int32
	NeedsUpdate bool
}, *dbus.Error,
) {
	return nil, nil
}

// getMenuProperty returns the menu's top-level properties (Version, Status,
// TextDirection).
func getMenuProperty(iface, prop string) (dbus.Variant, error) {
	if iface != "com.canonical.dbusmenu" {
		return dbus.Variant{}, errUnknownInterface
	}

	switch prop {
	case "Version":
		return dbus.MakeVariant(dbusmenuVersion), nil
	case propStatus:
		return dbus.MakeVariant("normal"), nil
	case "TextDirection":
		return dbus.MakeVariant("ltr"), nil
	default:
		return dbus.Variant{}, errUnknownProperty
	}
}

// menuItemByID returns a menu item by id under a brief read lock.
func menuItemByID(id int) (*MenuItem, bool) {
	menuItemsLock.RLock()
	defer menuItemsLock.RUnlock()

	item, ok := menuItems[id]

	return item, ok
}

// sendClicked sends a click to the item's channel without blocking and
// reports whether it was dropped.
func sendClicked(item *MenuItem) bool {
	if item.ClickedCh == nil {
		return false
	}

	select {
	case item.ClickedCh <- struct{}{}:
		return true
	default:
		return false
	}
}

// buildMenuNodeLocked builds the menuNode for parent id, recursing up to
// recursionDepth (-1 is unlimited). An empty propertyNames returns all.
// Caller holds menuItemsLock for read.
func buildMenuNodeLocked(parentID, recursionDepth int, propertyNames []string) menuNode {
	node := menuNode{
		ID:    parentID,
		Props: map[string]dbus.Variant{},
	}

	if parentID != 0 {
		if item, ok := menuItems[parentID]; ok {
			node.Props = item.props(propertyNames)
		}
	}

	var childIDs []int

	if parentID == 0 {
		childIDs = rootChildren
	} else if parent, ok := menuItems[parentID]; ok {
		childIDs = parent.children
	}

	if recursionDepth == 0 {
		return node
	}

	nextDepth := recursionDepth
	if nextDepth > 0 {
		nextDepth--
	}

	for _, cid := range childIDs {
		child := buildMenuNodeLocked(cid, nextDepth, propertyNames)
		node.Children = append(node.Children, dbus.MakeVariant(child))
	}

	return node
}

// pngToPixmaps decodes a PNG into an SNI IconPixmap. It returns nil for an
// invalid PNG so the tray registers without an icon.
func pngToPixmaps(png []byte) []pixmap {
	img, err := decodePNG(png)
	if err != nil {
		return nil
	}

	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	// ARGB32, network byte order: alpha, red, green, blue per pixel.
	data := make([]byte, 0, width*height*bytesPerPixel)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			px, _ := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			data = append(data, px.A, px.R, px.G, px.B)
		}
	}

	return []pixmap{{W: width, H: height, Data: data}}
}

// decodePNG wraps image.Decode with the PNG driver registered by the blank
// image/png import.
func decodePNG(b []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(b))

	return img, err
}
