package interfaces

// Widget-group builder (widgetGroup.js): builds custom
// interface definitions for interfaces absent from the
// cache, filling every client widget field with its
// default. Definitions are JSON-shaped maps served from
// /api/interfaces/<groupId>.

const (
	flagOp1 = 1 << 1
	flagOp2 = 1 << 2
	flagOp3 = 1 << 3
)

const (
	typeLayer     = 0
	typeRectangle = 3
	typeText      = 4
	typeGraphic   = 5
	typeModel     = 6
)

type widgetGroup struct {
	groupID int
	widgets []any
}

func createWidgetGroup(groupID int) *widgetGroup {
	return &widgetGroup{groupID: groupID}
}

func (g *widgetGroup) uid(component int) int { return (g.groupID << 16) | component }

// add appends one component with defaults overridden;
// returns its uid.
func (g *widgetGroup) add(component, parent int, overrides map[string]any) int {
	id := g.uid(component)
	widget := map[string]any{
		"uid": id, "id": id, "childIndex": -1, "parentUid": parent,
		"groupId": g.groupID, "fileId": component, "isIf3": true,
		"type": typeLayer, "contentType": 0,
		"rawX": 0, "rawY": 0, "rawWidth": 0, "rawHeight": 0,
		"widthMode": 0, "heightMode": 0, "xPositionMode": 0, "yPositionMode": 0,
		"x": 0, "y": 0, "width": 0, "height": 0,
		"scrollX": 0, "scrollY": 0, "scrollWidth": 0, "scrollHeight": 0,
		"isHidden": false, "hidden": false, "cachedHidden": false,
		"rootIndex": -1, "cycle": -1, "modelFrame": 0, "modelFrameCycle": 0,
		"aspectWidth": 1, "aspectHeight": 1, "itemId": -1, "itemQuantity": 0,
	}
	for key, value := range overrides {
		widget[key] = value
	}
	g.widgets = append(g.widgets, widget)
	return id
}

// definition is the registerCustomInterface payload.
func (g *widgetGroup) definition() map[string]any {
	return map[string]any{"groupId": g.groupID, "widgets": g.widgets}
}

// triggerVarints decodes a script trigger's unsigned
// varint arguments (widgetGroup.js triggerVarints).
func triggerVarints(argsData []byte) []int {
	ints := []int{}
	value, shift := 0, 0
	for _, b := range argsData {
		value |= int(b&0x7f) << shift
		shift += 7
		if b&0x80 != 0 {
			continue
		}
		ints = append(ints, value)
		value, shift = 0, 0
	}
	return ints
}
