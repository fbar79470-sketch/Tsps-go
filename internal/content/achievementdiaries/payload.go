package achievementdiaries

import (
	"reflect"
	"strings"

	"osrs-go-server/internal/game"
)

// Payload normalisation: diary:* events arrive in every shape
// the emitting content already uses — per-package structs
// (fletching/woodcutting/prayer DiaryTaskEvent and friends),
// maps (farming, construction), and the Lumbridge producers'
// own success structs. The plan forbids churning those
// emitters, so fields are read (and answer fields written) by
// reflection over structs and by key over maps. Invalid input
// leaves the payload untouched: fail-closed, as in TS.

// payloadField reads a named field from a struct (exported
// field, case-insensitive) or a map (key, case-insensitive,
// first letter may differ in case: "player" vs Player).
func payloadField(payload any, name string) (any, bool) {
	if payload == nil {
		return nil, false
	}
	if m, ok := payload.(map[string]any); ok {
		for key, value := range m {
			if strings.EqualFold(key, name) {
				return value, true
			}
		}
		return nil, false
	}
	v := reflect.ValueOf(payload)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil, false
	}
	field := v.FieldByNameFunc(func(fieldName string) bool {
		return strings.EqualFold(fieldName, name)
	})
	if !field.IsValid() || !field.CanInterface() {
		return nil, false
	}
	return field.Interface(), true
}

// setPayloadField writes an answer field back into a map or a
// struct pointer. It reports whether the write landed; a
// struct without the field (every diary:task emitter today)
// simply keeps its zero answer.
func setPayloadField(payload any, name string, value any) bool {
	if m, ok := payload.(map[string]any); ok {
		// Prefer the existing key's spelling.
		for key := range m {
			if strings.EqualFold(key, name) {
				m[key] = value
				return true
			}
		}
		m[strings.ToLower(name[:1])+name[1:]] = value
		return true
	}
	v := reflect.ValueOf(payload)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return false
	}
	v = v.Elem()
	if v.Kind() != reflect.Struct {
		return false
	}
	field := v.FieldByNameFunc(func(fieldName string) bool {
		return strings.EqualFold(fieldName, name)
	})
	if !field.IsValid() || !field.CanSet() {
		return false
	}
	target := reflect.ValueOf(value)
	if !target.Type().AssignableTo(field.Type()) {
		if target.Type().ConvertibleTo(field.Type()) {
			target = target.Convert(field.Type())
		} else {
			return false
		}
	}
	field.Set(target)
	return true
}

func payloadPlayer(payload any) *game.Player {
	value, ok := payloadField(payload, "Player")
	if !ok {
		return nil
	}
	player, _ := value.(*game.Player)
	return player
}

func payloadString(payload any, name string) (string, bool) {
	value, ok := payloadField(payload, name)
	if !ok {
		return "", false
	}
	text, ok := value.(string)
	return text, ok
}

func payloadInt(payload any, name string) (int, bool) {
	value, ok := payloadField(payload, name)
	if !ok {
		return 0, false
	}
	switch v := value.(type) {
	case int:
		return v, true
	case int32:
		return int(v), true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	case float32:
		return int(v), true
	}
	// Named integer types (game.Location fields aside, skill
	// indexes and the like) convert through reflection.
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int(rv.Uint()), true
	}
	return 0, false
}

func payloadBool(payload any, name string) (bool, bool) {
	value, ok := payloadField(payload, name)
	if !ok {
		return false, false
	}
	flag, ok := value.(bool)
	return flag, ok
}

func payloadLocation(payload any, name string) (game.Location, bool) {
	value, ok := payloadField(payload, name)
	if !ok {
		return game.Location{}, false
	}
	switch v := value.(type) {
	case game.Location:
		return v, true
	case *game.Location:
		if v != nil {
			return *v, true
		}
	case map[string]any:
		x, xOK := payloadInt(v, "x")
		y, yOK := payloadInt(v, "y")
		z, _ := payloadInt(v, "z")
		if xOK && yOK {
			return game.Location{X: x, Y: y, Z: z}, true
		}
	}
	return game.Location{}, false
}
