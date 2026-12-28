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

// Binds properties to the target struct using field names.
// Prefixes are processed sequentially, with later prefixes overriding earlier ones.
func ConfigurationProperties[T any](target *T, prefixes ...string) *T {
	BindConfigurationPropertiesAny(target, prefixes...)
	return target
}

// Binds properties to the target struct using field names.
// Prefixes are processed sequentially, with later prefixes overriding earlier ones.
func BindConfigurationPropertiesAny(target any, prefixes ...string) any {
	targetValue := reflect.ValueOf(target).Elem()
	sources := Instance().propertySources()

	for _, prefix := range prefixes {
		bindConfigurationProperties(prefix, targetValue, sources)
	}

	return target
}

func bindConfigurationProperties(prefix string, targetValue reflect.Value, sources []PropertySource) bool {
	targetType := targetValue.Type()
	bound := false

	for i := 0; i < targetType.NumField(); i++ {
		field := targetType.Field(i)
		fieldValue := targetValue.Field(i)

		if bindConfigurationProperty(prefix+"."+field.Name, fieldValue, sources) {
			bound = true
			continue
		}

		if unicode.IsUpper(rune(field.Name[0])) {
			decapitalizedName := strings.ToLower(field.Name[:1]) + field.Name[1:]
			if bindConfigurationProperty(prefix+"."+decapitalizedName, fieldValue, sources) {
				bound = true
			}
		}
	}

	return bound
}

func bindConfigurationProperty(key string, targetValue reflect.Value, sources []PropertySource) bool {
	switch targetValue.Kind() {
	case reflect.Map:
		return bindConfigurationMap(key, targetValue, sources)
	case reflect.Slice:
		return bindConfigurationSlice(key, targetValue, sources)
	case reflect.Struct, reflect.Pointer, reflect.Interface:
		return bindConfigurationElement(key, targetValue, sources)
	default:
		return bindDirectProperty(key, targetValue, sources)
	}
}

func bindDirectProperty(key string, targetValue reflect.Value, sources []PropertySource) bool {
	rawValue := Instance().lookupRawPropertyIn(key, sources)
	if !rawValue.Present() {
		return false
	}

	value := ResolveRequiredPlaceholders(rawValue.Value())
	converted := convertAsType(value, targetValue.Type())
	refl.Settable(targetValue).Set(reflect.ValueOf(converted))
	return true
}

func bindConfigurationMap(key string, targetValue reflect.Value, sources []PropertySource) bool {
	if bindDirectProperty(key, targetValue, sources) {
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

		if bindConfigurationElement(key+"."+name, element, sources) {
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

func bindConfigurationSlice(key string, targetValue reflect.Value, sources []PropertySource) bool {
	sliceType := targetValue.Type()
	for _, source := range sources {
		if source.HasProperty(key) {
			if strings.TrimSpace(source.Property(key)) == "[]" {
				refl.Settable(targetValue).Set(reflect.MakeSlice(sliceType, 0, 0))
				return true
			}

			return bindDirectProperty(key, targetValue, []PropertySource{source})
		}

		indices := discoverSliceIndices(key, source)
		if len(indices) == 0 {
			continue
		}

		result := reflect.MakeSlice(sliceType, len(indices), len(indices))
		for i, index := range indices {
			lang.Assert(index == i, "Non-contiguous slice indices for property %s", key)

			elementKey := fmt.Sprintf("%s[%d]", key, index)
			lang.Assert(bindConfigurationElement(elementKey, result.Index(i), []PropertySource{source}), "Cannot bind configuration element %s", elementKey)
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

func bindConfigurationElement(key string, targetValue reflect.Value, sources []PropertySource) bool {
	if bindDirectProperty(key, targetValue, sources) {
		return true
	}

	switch targetValue.Kind() {
	case reflect.Struct:
		if !hasNestedProperties(key, sources) {
			return false
		}
		return bindConfigurationProperties(key, targetValue, sources)

	case reflect.Pointer:
		if targetValue.Type().Elem().Kind() != reflect.Struct || !hasNestedProperties(key, sources) {
			return false
		}
		if !targetValue.IsNil() {
			return bindConfigurationProperties(key, targetValue.Elem(), sources)
		}
		element := reflect.New(targetValue.Type().Elem())
		if !bindConfigurationProperties(key, element.Elem(), sources) {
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
		return bindConfigurationElement(key, element, sources)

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

// Binds properties to the target struct using field tags.
func BindProperties[T any](target *T) *T {
	BindPropertiesAny(target)
	return target
}

// Binds properties to the target struct using field tags.
func BindPropertiesAny(target any) any {
	refl.ForEachTaggedField(target, ValueTag, func(field refl.Field) {
		defer err.Catch(func(e any) {
			panic(err.NewRuntimeExceptionFrom(fmt.Sprintf("Cannot bind configuration value '%s' to field '%s'", field.TagValue, field.Field.Name), e))
		})
		value := ResolveRequiredPlaceholders(field.TagValue)
		converted := convertAsType(value, field.Type)
		field.Value.Set(reflect.ValueOf(converted))
	})

	return target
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
