package forms

import "reflect"

// StructType is the type a form validates into.
func StructType(f *Form) reflect.Type { return f.typ }
