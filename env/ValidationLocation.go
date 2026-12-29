package env

import (
	"fmt"
	"reflect"

	refl "github.com/go-jang/go/lang/reflect"
)

type validationLocation struct {
	path string
	read func() reflect.Value
}

func (this validationLocation) field(parent reflect.Value, index int) validationLocation {
	name := parent.Type().Field(index).Name
	if this.path != "" {
		name = "." + name
	}
	return this.child(name, parent, func(value reflect.Value) reflect.Value {
		return validationFieldValue(value, index)
	})
}

func (this validationLocation) elem(parent reflect.Value) validationLocation {
	return this.child("", parent, func(value reflect.Value) reflect.Value {
		return value.Elem()
	})
}

func (this validationLocation) index(parent reflect.Value, index int) validationLocation {
	return this.child(fmt.Sprintf("[%d]", index), parent, func(value reflect.Value) reflect.Value {
		if index >= value.Len() {
			return reflect.Value{}
		}
		return value.Index(index)
	})
}

func (this validationLocation) mapIndex(parent reflect.Value, key reflect.Value, suffix string) validationLocation {
	return this.child(suffix, parent, func(value reflect.Value) reflect.Value {
		return value.MapIndex(key)
	})
}

func (this validationLocation) child(suffix string, parent reflect.Value, read func(reflect.Value) reflect.Value) validationLocation {
	parentType := parent.Type()
	return validationLocation{path: this.path + suffix, read: func() reflect.Value {
		value := this.read()
		if !value.IsValid() || value.Type() != parentType {
			return reflect.Value{}
		}
		return read(value)
	}}
}

func validationFieldValue(value reflect.Value, index int) reflect.Value {
	fieldValue := value.Field(index)
	if fieldValue.CanInterface() {
		return fieldValue
	}

	if !fieldValue.CanAddr() {
		copyValue := reflect.New(value.Type()).Elem()
		copyValue.Set(value)
		fieldValue = copyValue.Field(index)
	}

	return refl.Settable(fieldValue)
}
