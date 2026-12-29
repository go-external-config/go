package env

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

type validationContext struct {
	targets      *validationTargets
	location     validationLocation
	validateOnly bool
}

func newValidationContext(targetValue reflect.Value) validationContext {
	return validationContext{
		targets:  newValidationTargets(),
		location: validationLocation{read: func() reflect.Value { return targetValue }},
	}
}

func (this validationContext) withLocation(location validationLocation) validationContext {
	this.location = location
	return this
}

func (this validationContext) collect(targetValue reflect.Value) {
	this.validateOnly = true
	for targetValue.Kind() == reflect.Interface {
		if targetValue.IsNil() {
			return
		}
		this.location = this.location.elem(targetValue)
		targetValue = targetValue.Elem()
	}

	if !this.targets.detector.Enter(targetValue) {
		return
	}
	defer this.targets.detector.Leave(targetValue)

	switch targetValue.Kind() {
	case reflect.Struct:
		bindConfigurationProperties(targetValue, "", nil, this)
	case reflect.Pointer:
		if !targetValue.IsNil() {
			this.withLocation(this.location.elem(targetValue)).collect(targetValue.Elem())
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < targetValue.Len(); i++ {
			this.withLocation(this.location.index(targetValue, i)).collect(targetValue.Index(i))
		}
	case reflect.Map:
		keys := targetValue.MapKeys()
		if targetValue.Type().Key().Kind() == reflect.String {
			slices.SortFunc(keys, func(a, b reflect.Value) int { return strings.Compare(a.String(), b.String()) })
		} else {
			this.targets.remove(this.location.path)
		}
		for i, key := range keys {
			suffix := fmt.Sprintf("[%d]", i)
			if targetValue.Type().Key().Kind() == reflect.String {
				suffix = "[" + strconv.Quote(key.String()) + "]"
			}
			this.withLocation(this.location.mapIndex(targetValue, key, suffix)).collect(targetValue.MapIndex(key))
		}
	}
}
