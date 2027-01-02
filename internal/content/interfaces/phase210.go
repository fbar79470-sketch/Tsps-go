package interfaces

import (
	"reflect"

	"osrs-go-server/internal/game"
)

// Phase 210 gap fix: agent:advance-time is emitted as a
// typed request (Player/Ms/HandledBy); BankPin's listener
// asserted map[string]any and never fired, so the
// advance_time tool never moved PIN timers. advanceTime210
// reads both shapes; mark records "BankPin" in HandledBy.
func advanceTime210(payload any) (*game.Player, int64, func()) {
	if m, ok := payload.(map[string]any); ok {
		p, _ := m["player"].(*game.Player)
		ms, _ := attrInt(m["ms"])
		var mark func()
		if handledBy, ok := m["handledBy"].(*[]string); ok && handledBy != nil {
			mark = func() { *handledBy = append(*handledBy, "BankPin") }
		}
		return p, int64(ms), mark
	}
	if payload == nil {
		return nil, 0, nil
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, 0, nil
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil, 0, nil
	}
	var p *game.Player
	if field := value.FieldByName("Player"); field.IsValid() {
		p, _ = field.Interface().(*game.Player)
	}
	var ms int64
	if field := value.FieldByName("Ms"); field.IsValid() {
		switch field.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			ms = field.Int()
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			ms = int64(field.Uint())
		}
	}
	var mark func()
	if field := value.FieldByName("HandledBy"); field.IsValid() && field.CanSet() &&
		field.Type() == reflect.TypeOf([]string{}) {
		mark = func() {
			field.Set(reflect.Append(field, reflect.ValueOf("BankPin")))
		}
	}
	return p, ms, mark
}
