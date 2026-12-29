package validation

import (
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-external-config/go/str"
	"github.com/go-jang/go/lang"
)

const ValidateTag = "validate"

func ValidateField(value reflect.Value, path string, tag string, evaluateExpression func(reflect.Value, string) any) {
	if strings.TrimSpace(tag) == "" {
		return
	}

	for _, constraint := range parseConstraints(tag) {
		if strings.HasPrefix(constraint, "#{") {
			result := evaluateExpression(value, constraint)
			valid, ok := result.(bool)
			lang.Assert(ok, "Validation expression '%s' on field '%s' must return boolean, got %T", constraint, path, result)
			lang.Assert(valid, "Configuration validation failed for field '%s': %s", path, constraint)
		} else {
			validateConstraint(value, path, constraint)
		}
	}
}

func validateConstraint(value reflect.Value, path string, constraint string) {
	name, argument, hasArgument := strings.Cut(constraint, "=")

	switch name {
	case "notNil", "notEmpty", "notBlank", "positive", "positiveOrZero", "negative", "negativeOrZero":
		lang.Assert(!hasArgument, "Unexpected argument for validation constraint '%s' on field '%s'", name, path)
	case "min", "max", "regex":
		lang.Assert(hasArgument, "Missing argument for validation constraint '%s' on field '%s'", name, path)
	default:
		lang.Assert(false, "Unknown validation constraint '%s' on field '%s'", name, path)
	}

	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			lang.Assert(name != "notNil", "Configuration validation failed for field '%s': %s", path, constraint)
			return
		} else if name == "notNil" && value.Kind() == reflect.Pointer {
			return
		}
		value = value.Elem()
	}

	valid := false

	switch name {
	case "notNil":
		switch value.Kind() {
		case reflect.Map, reflect.Slice, reflect.Chan, reflect.Func, reflect.UnsafePointer:
			valid = !value.IsNil()
		default:
			lang.Assert(false, "Constraint '%s' is not applicable to field '%s' of type %s", name, path, value.Type())
		}
	case "notEmpty":
		valid = validationLength(value, path, name) > 0
	case "notBlank":
		lang.Assert(value.Kind() == reflect.String, "Constraint '%s' is not applicable to field '%s' of type %s", name, path, value.Type())
		valid = strings.TrimSpace(value.String()) != ""
	case "min", "max":
		valid = validateBound(value, path, name, argument)
	case "positive", "positiveOrZero", "negative", "negativeOrZero":
		valid = validateSign(value, path, name)
	case "regex":
		lang.Assert(value.Kind() == reflect.String, "Constraint '%s' is not applicable to field '%s' of type %s", name, path, value.Type())
		pattern, e := regexp.Compile(argument)
		lang.Assert(e == nil, "Invalid regular expression '%s' on field '%s': %v", argument, path, e)
		valid = pattern.MatchString(value.String())
	}

	lang.Assert(valid, "Configuration validation failed for field '%s': %s", path, constraint)
}

func validationLength(value reflect.Value, path string, constraint string) int {
	switch value.Kind() {
	case reflect.String:
		return utf8.RuneCountInString(value.String())
	case reflect.Array, reflect.Slice, reflect.Map:
		return value.Len()
	default:
		lang.Assert(false, "Constraint '%s' is not applicable to field '%s' of type %s", constraint, path, value.Type())
		return 0
	}
}

func validateBound(value reflect.Value, path string, constraint string, argument string) bool {
	switch value.Kind() {
	case reflect.String, reflect.Array, reflect.Slice, reflect.Map:
		length := validationLength(value, path, constraint)
		bound := str.ParseOfType(argument, reflect.TypeOf(int(0))).(int)
		lang.Assert(bound >= 0, "Negative length bound for constraint '%s' on field '%s'", constraint, path)
		return compareBound(length, bound, constraint)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		bound := reflect.ValueOf(str.ParseOfType(argument, value.Type()))
		return compareBound(value.Int(), bound.Int(), constraint)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		bound := reflect.ValueOf(str.ParseOfType(argument, value.Type()))
		return compareBound(value.Uint(), bound.Uint(), constraint)
	case reflect.Float32, reflect.Float64:
		bound := reflect.ValueOf(str.ParseOfType(argument, value.Type()))
		return compareBound(value.Float(), bound.Float(), constraint)
	default:
		lang.Assert(false, "Constraint '%s' is not applicable to field '%s' of type %s", constraint, path, value.Type())
		return false
	}
}

func compareBound[T int | int64 | uint64 | float64](value T, bound T, constraint string) bool {
	switch constraint {
	case "min":
		return value >= bound
	case "max":
		return value <= bound
	}
	return false
}

func validateSign(value reflect.Value, path string, constraint string) bool {
	switch value.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return compareSign(value.Int(), constraint)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return compareSign(value.Uint(), constraint)
	case reflect.Float32, reflect.Float64:
		return compareSign(value.Float(), constraint)
	default:
		lang.Assert(false, "Constraint '%s' is not applicable to field '%s' of type %s", constraint, path, value.Type())
		return false
	}
}

func compareSign[T int64 | uint64 | float64](value T, constraint string) bool {
	switch constraint {
	case "positive":
		return value > 0
	case "positiveOrZero":
		return value >= 0
	case "negative":
		return value < 0
	case "negativeOrZero":
		return value <= 0
	}
	return false
}
