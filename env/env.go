package env

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-errr/go/err"
	"github.com/go-external-config/go/str"
	"github.com/go-external-config/go/validation"
	"github.com/go-jang/go/lang"
	refl "github.com/go-jang/go/lang/reflect"
	"github.com/go-jang/go/util/concurrent"
)

const ValueTag = "value"

func HasProperty(key string) bool {
	return Instance().hasProperty(key)
}

func Property(key string) string {
	return Instance().property(key)
}

// Expression to evaluate against environment properties
//
//	require.Equal(t, "value", env.Value[string]("${key:default}"))
//	require.Equal(t, []string{"host1", "host2", "host3"}, env.Value[[]string]("#{split('${servers}', ',')}"))
func Value[T any](expression string) T {
	return convertAs[T](ResolveRequiredPlaceholders(expression))
}

func ResolvePlaceholders(expression string) any {
	return Instance().resolvePlaceholders(expression)
}

func ResolveRequiredPlaceholders(expression string) any {
	return Instance().resolveRequiredPlaceholders(expression)
}

// Configures and validates the target object.
//
// Processes value tags to bind individual fields to explicitly specified
// properties or expressions. Value binding is non-recursive.
//
// Specify configuration prefixes to bind multiple fields from a common location
// in the configuration hierarchy. Properties are bound recursively by field name,
// following the configuration tree.
//
// Value binding is performed first. Configuration prefixes are applied
// sequentially, with later prefixes overriding earlier values.
// Validation is performed after all binding is complete.
func ConfigurationProperties[T any](target *T, prefixes ...string) *T {
	BindConfigurationPropertiesAny(target, prefixes...)
	return target
}

// BindConfigurationPropertiesAny is the non-generic equivalent of ConfigurationProperties.
func BindConfigurationPropertiesAny(target any, prefixes ...string) any {
	bindProperties(target)

	targetValue := reflect.ValueOf(target).Elem()
	sources := Instance().propertySources()
	validationCtx := newValidationContext(targetValue)

	if len(prefixes) == 0 {
		validationCtx.validateOnly = true
		bindConfigurationProperties(targetValue, "", nil, validationCtx)
	}

	for _, prefix := range prefixes {
		bindConfigurationProperties(targetValue, prefix, sources, validationCtx)
	}

	validationCtx.targets.validate()
	return target
}

func bindConfigurationProperties(targetValue reflect.Value, prefix string, sources []PropertySource, validationCtx validationContext) bool {
	targetType := targetValue.Type()
	validationCtx.targets.put(validationCtx.location)
	bound := false

	for i := 0; i < targetType.NumField(); i++ {
		field := targetType.Field(i)
		fieldValue := targetValue.Field(i)
		fieldValidationCtx := validationCtx.withLocation(validationCtx.location.field(targetValue, i))

		if !validationCtx.validateOnly {
			if bindConfigurationProperty(fieldValue, prefix+"."+field.Name, sources, fieldValidationCtx) {
				bound = true
			} else if unicode.IsUpper(rune(field.Name[0])) {
				decapitalizedName := strings.ToLower(field.Name[:1]) + field.Name[1:]
				if bindConfigurationProperty(fieldValue, prefix+"."+decapitalizedName, sources, fieldValidationCtx) {
					bound = true
				}
			}
		}

		if _, validate := field.Tag.Lookup(validation.ValidateTag); validate {
			fieldValidationCtx.collect(validationFieldValue(targetValue, i))
		}
	}

	return bound
}

func bindConfigurationProperty(targetValue reflect.Value, key string, sources []PropertySource, validationCtx validationContext) bool {
	switch targetValue.Kind() {
	case reflect.Map:
		return bindConfigurationMap(targetValue, key, sources, validationCtx)
	case reflect.Slice:
		return bindConfigurationSlice(targetValue, key, sources, validationCtx)
	case reflect.Struct, reflect.Pointer, reflect.Interface:
		return bindConfigurationElement(targetValue, key, sources, validationCtx)
	default:
		return bindDirectProperty(targetValue, key, sources, validationCtx)
	}
}

func bindDirectProperty(targetValue reflect.Value, key string, sources []PropertySource, validationCtx validationContext) bool {
	rawValue := Instance().lookupRawPropertyIn(key, sources)
	if !rawValue.Present() {
		return false
	}

	value := ResolveRequiredPlaceholders(rawValue.Value())
	converted := convertAsType(value, targetValue.Type())
	refl.Settable(targetValue).Set(reflect.ValueOf(converted))
	switch targetValue.Kind() {
	case reflect.Struct, reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Array:
		validationCtx.targets.remove(validationCtx.location.path)
	}
	return true
}

func bindConfigurationMap(targetValue reflect.Value, key string, sources []PropertySource, validationCtx validationContext) bool {
	if bindDirectProperty(targetValue, key, sources, validationCtx) {
		return true
	}

	mapType := targetValue.Type()
	if mapType.Key().Kind() != reflect.String {
		return false
	}

	keys := discoverMapKeys(key, sources)
	if len(keys) == 0 {
		return false
	}

	targetValue = refl.Settable(targetValue)
	if targetValue.IsNil() {
		targetValue.Set(reflect.MakeMap(mapType))
	}

	for _, name := range keys {
		mapKey := reflect.ValueOf(name).Convert(mapType.Key())
		element := reflect.New(mapType.Elem()).Elem()

		existing := targetValue.MapIndex(mapKey)
		if existing.IsValid() {
			element.Set(existing)
		}

		elementValidationCtx := validationCtx.withLocation(validationCtx.location.mapIndex(targetValue, mapKey, "["+strconv.Quote(name)+"]"))
		if bindConfigurationElement(element, key+"."+name, sources, elementValidationCtx) {
			targetValue.SetMapIndex(mapKey, element)
		}
	}

	return true
}

func discoverMapKeys(key string, sources []PropertySource) []string {
	prefix := key + "."
	keys := make(map[string]struct{})

	for _, source := range sources {
		for name := range source.Properties() {
			if strings.HasPrefix(name, prefix) {
				suffix := strings.TrimPrefix(name, prefix)
				mapKey, _, _ := strings.Cut(suffix, ".")
				if mapKey != "" {
					keys[mapKey] = struct{}{}
				}
			}
		}
	}

	result := make([]string, 0, len(keys))
	for name := range keys {
		result = append(result, name)
	}

	slices.Sort(result)
	return result
}

func bindConfigurationSlice(targetValue reflect.Value, key string, sources []PropertySource, validationCtx validationContext) bool {
	sliceType := targetValue.Type()
	for _, source := range sources {
		if source.HasProperty(key) {
			if strings.TrimSpace(source.Property(key)) == "[]" {
				refl.Settable(targetValue).Set(reflect.MakeSlice(sliceType, 0, 0))
				validationCtx.targets.remove(validationCtx.location.path)
				return true
			}

			return bindDirectProperty(targetValue, key, []PropertySource{source}, validationCtx)
		}

		indices := discoverSliceIndices(key, source)
		if len(indices) == 0 {
			continue
		}

		validationCtx.targets.remove(validationCtx.location.path)
		result := reflect.MakeSlice(sliceType, len(indices), len(indices))
		for i, index := range indices {
			lang.Assert(index == i, "Non-contiguous slice indices for property %s", key)

			elementKey := fmt.Sprintf("%s[%d]", key, index)
			elementValidationCtx := validationCtx.withLocation(validationCtx.location.index(result, i))
			lang.Assert(bindConfigurationElement(result.Index(i), elementKey, []PropertySource{source}, elementValidationCtx), "Cannot bind configuration element %s", elementKey)
		}

		refl.Settable(targetValue).Set(result)
		return true
	}

	return false
}

func discoverSliceIndices(key string, source PropertySource) []int {
	prefix := key + "["
	indices := make(map[int]struct{})

	for name := range source.Properties() {
		if !strings.HasPrefix(name, prefix) {
			continue
		}

		suffix := strings.TrimPrefix(name, prefix)
		indexValue, remainder, found := strings.Cut(suffix, "]")
		if !found {
			continue
		}

		if remainder != "" && !strings.HasPrefix(remainder, ".") {
			continue
		}

		index, e := strconv.Atoi(indexValue)
		lang.Assert(e == nil && index >= 0, "Invalid slice index in property %s", name)

		indices[index] = struct{}{}
	}

	result := make([]int, 0, len(indices))
	for index := range indices {
		result = append(result, index)
	}

	slices.Sort(result)
	return result
}

func bindConfigurationElement(targetValue reflect.Value, key string, sources []PropertySource, validationCtx validationContext) bool {
	if bindDirectProperty(targetValue, key, sources, validationCtx) {
		return true
	}

	switch targetValue.Kind() {
	case reflect.Struct:
		if !hasNestedProperties(key, sources) {
			return false
		}
		return bindConfigurationProperties(targetValue, key, sources, validationCtx)

	case reflect.Pointer:
		if targetValue.Type().Elem().Kind() != reflect.Struct || !hasNestedProperties(key, sources) {
			return false
		}
		elementValidationCtx := validationCtx.withLocation(validationCtx.location.elem(targetValue))
		if !targetValue.IsNil() {
			return bindConfigurationProperties(targetValue.Elem(), key, sources, elementValidationCtx)
		}
		element := reflect.New(targetValue.Type().Elem())
		if !bindConfigurationProperties(element.Elem(), key, sources, elementValidationCtx) {
			return false
		}
		refl.Settable(targetValue).Set(element)
		return true

	case reflect.Interface:
		if targetValue.IsNil() || !hasNestedProperties(key, sources) {
			return false
		}
		element := targetValue.Elem()
		if element.Kind() != reflect.Pointer || element.IsNil() || element.Type().Elem().Kind() != reflect.Struct {
			return false
		}
		elementValidationCtx := validationCtx.withLocation(validationCtx.location.elem(targetValue))
		return bindConfigurationElement(element, key, sources, elementValidationCtx)

	default:
		return false
	}
}

func hasNestedProperties(key string, sources []PropertySource) bool {
	prefix := key + "."
	for _, source := range sources {
		for name := range source.Properties() {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		}
	}
	return false
}

func bindProperties(target any) {
	refl.ForEachTaggedField(target, ValueTag, func(field refl.Field) {
		defer err.Catch(func(e any) {
			panic(err.NewRuntimeExceptionFrom(fmt.Sprintf("Cannot bind configuration value '%s' to field '%s'", field.TagValue, field.Field.Name), e))
		})
		value := ResolveRequiredPlaceholders(field.TagValue)
		converted := convertAsType(value, field.Type)
		field.Value.Set(reflect.ValueOf(converted))
	})
}

// last wins
func ActiveProfiles() []string {
	return Instance().activeProfiles()
}

// Determine whether one or more of the given profiles is active.
//
// If a profile begins with '!' the logic is inverted, meaning this method will return true if the given profile is not active.
// For example, env.MatchesProfiles("p1", "!p2") will return true if profile 'p1' is active or 'p2' is not active.
// A compound expression allows for more complicated profile logic to be expressed, for example "production & cloud".
func MatchesProfiles(profiles ...string) bool {
	return Instance().matchesProfiles(profiles...)
}

// Bootstrap new environment with profiles listed, last wins.
// Do nothing if the same profiles are already set in the specified order.
func SetActiveProfiles(profiles string) {
	concurrent.Synchronized(&environmentMu, func() {
		if environment != nil && slices.Equal(environment.activeProfiles(), splitProfiles(profiles)) {
			return
		}

		environment = newEnvironment(profiles)
	})
}

func splitProfiles(profiles string) []string {
	profiles = strings.TrimSpace(profiles)
	if profiles == "" {
		return nil
	}

	result := make([]string, 0)
	for _, profile := range profileSeparator.Split(profiles, -1) {
		if profile != "" && !slices.Contains(result, profile) {
			result = append(result, profile)
		}
	}
	return result
}

func PropertySources() []PropertySource {
	return Instance().propertySources()
}

// Register custom property source to implement additional logic for properties processing, like property=base64:dGVzdAo=.
// See Base64PropertySource (available by default) and RsaPropertySource
func RegisterPropertySource(source PropertySource) {
	concurrent.Synchronized(&environmentMu, func() {
		registeredPropertySources = append(registeredPropertySources, source)
		if environment != nil {
			environment.addPropertySource(source)
		}
	})
}

// Add custom context variables to be evaluated.
// See env.ExprProcessor for expressions and variables available by default.
//
//	env.SetContextVariable("runtime", map[string]any{
//		"NumCPU": runtime.NumCPU(),
//	})
func SetContextVariable(key string, value any) {
	concurrent.Synchronized(&environmentMu, func() {
		contextVariables[key] = value
		if environment != nil {
			environment.setContextVariable(key, value)
		}
	})
}

func convertAs[T any](value any) T {
	return convertAsType(value, lang.TypeOf[T]()).(T)
}

func convertAsType(value any, t reflect.Type) any {
	switch t.Kind() {
	case reflect.String:
		switch v := value.(type) {
		case string:
			return v
		default:
			return fmt.Sprint(v)
		}
	default:
		switch v := value.(type) {
		case string:
			return str.ParseOfType(v, t)
		default:
			val := reflect.ValueOf(value)
			lang.Assert(val.Type().ConvertibleTo(t), "Cannot convert %s %v to %v", val.Type().Name(), value, t.Name())
			return val.Convert(t).Interface()
		}
	}
}
