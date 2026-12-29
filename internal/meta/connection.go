package meta

import "reflect"

// PicksConnection reports whether On chose the database of a *model.Builder.
// The framework keeps that to itself. A builder it can't read is taken to have
// chosen one.
func PicksConnection(builder any) bool {
	value := reflect.ValueOf(builder)
	if value.Kind() != reflect.Pointer || value.IsNil() || value.Elem().Kind() != reflect.Struct {
		return true
	}
	conn := value.Elem().FieldByName("conn")

	return conn.Kind() != reflect.Pointer || !conn.IsNil()
}
