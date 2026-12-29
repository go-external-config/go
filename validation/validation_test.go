package validation

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestValidationConstraints(test *testing.T) {
	type Port int

	port := 8080
	var nilPort *int
	var nilSlice []string
	var nilMap map[string]int

	tests := []struct {
		value      any
		constraint string
		valid      bool
	}{
		{&port, "notNil", true},
		{nilPort, "notNil", false},
		{[]string{}, "notNil", true},
		{nilSlice, "notNil", false},
		{map[string]int{}, "notNil", true},
		{nilMap, "notNil", false},

		{"localhost", "notEmpty", true},
		{" ", "notEmpty", true},
		{"", "notEmpty", false},
		{[]string{"Live"}, "notEmpty", true},
		{[]string{}, "notEmpty", false},
		{nilSlice, "notEmpty", false},
		{map[string]int{"Live": 100}, "notEmpty", true},
		{map[string]int{}, "notEmpty", false},
		{nilMap, "notEmpty", false},
		{[1]int{}, "notEmpty", true},
		{[0]int{}, "notEmpty", false},

		{"localhost", "notBlank", true},
		{" localhost ", "notBlank", true},
		{"", "notBlank", false},
		{" \t\n", "notBlank", false},
		{"\u00a0", "notBlank", false},

		{1024, "min=1024", true},
		{1023, "min=1024", false},
		{65535, "max=65535", true},
		{65536, "max=65535", false},
		{Port(8080), "min=1024", true},
		{Port(8080), "max=65535", true},
		{-10, "min=-10", true},
		{-11, "min=-10", false},

		{uint64(100), "min=100", true},
		{uint64(99), "min=100", false},
		{uint64(100), "max=100", true},
		{uint64(101), "max=100", false},
		{uint64(math.MaxUint64), "max=18446744073709551614", false},
		{int64(math.MaxInt64), "max=9223372036854775806", false},

		{float32(1.5), "min=1.5", true},
		{float32(1.4), "min=1.5", false},
		{float64(1.5), "max=1.5", true},
		{float64(1.6), "max=1.5", false},

		{100 * time.Millisecond, "min=100ms", true},
		{99 * time.Millisecond, "min=100ms", false},
		{5 * time.Minute, "max=5m", true},
		{6 * time.Minute, "max=5m", false},

		{"abc", "min=3", true},
		{"ab", "min=3", false},
		{"abc", "max=3", true},
		{"abcd", "max=3", false},
		{"Київ", "min=4", true},
		{"Київ", "max=4", true},
		{"Київ", "max=3", false},

		{[]int{1, 2}, "min=2", true},
		{[]int{1}, "min=2", false},
		{[]int{1, 2}, "max=2", true},
		{[]int{1, 2, 3}, "max=2", false},
		{nilSlice, "min=0", true},
		{nilSlice, "min=1", false},
		{nilSlice, "max=0", true},

		{map[string]int{"Live": 100}, "min=1", true},
		{map[string]int{}, "min=1", false},
		{map[string]int{"Live": 100}, "max=1", true},
		{map[string]int{"Live": 100, "Meta": 10}, "max=1", false},
		{nilMap, "min=0", true},
		{nilMap, "min=1", false},

		{[2]int{}, "min=2", true},
		{[2]int{}, "min=3", false},
		{[2]int{}, "max=2", true},
		{[2]int{}, "max=1", false},

		{1, "positive", true},
		{0, "positive", false},
		{-1, "positive", false},
		{1, "positiveOrZero", true},
		{0, "positiveOrZero", true},
		{-1, "positiveOrZero", false},

		{-1, "negative", true},
		{0, "negative", false},
		{1, "negative", false},
		{-1, "negativeOrZero", true},
		{0, "negativeOrZero", true},
		{1, "negativeOrZero", false},

		{uint(1), "positive", true},
		{uint(0), "positive", false},
		{uint(0), "positiveOrZero", true},
		{uint(0), "negative", false},
		{uint(0), "negativeOrZero", true},
		{uint(1), "negativeOrZero", false},

		{float64(0.1), "positive", true},
		{float64(-0.1), "negative", true},
		{math.NaN(), "positive", false},
		{math.NaN(), "positiveOrZero", false},
		{math.NaN(), "negative", false},
		{math.NaN(), "negativeOrZero", false},

		{time.Second, "positive", true},
		{time.Duration(0), "positive", false},
		{-time.Second, "negative", true},

		{"localhost", "regex=^[a-z]+$", true},
		{"localhost123", "regex=^[a-z]+$", false},
		{"abc", "regex=^[a-z]{2,4}$", true},
		{"a=b", "regex=^a=b$", true},

		{&port, "min=1024", true},
		{&port, "max=1024", false},
		{nilPort, "min=1024", true},
		{nilPort, "max=65535", true},
		{nilPort, "positive", true},
	}

	for _, item := range tests {
		if item.valid {
			require.NotPanics(test, func() {
				validateConstraint(reflect.ValueOf(item.value), "field", item.constraint)
			}, "Value: %v, constraint: %s", item.value, item.constraint)
		} else {
			require.Panics(test, func() {
				validateConstraint(reflect.ValueOf(item.value), "field", item.constraint)
			}, "Value: %v, constraint: %s", item.value, item.constraint)
		}
	}
}

func TestValidationConstraintDeclarationErrors(test *testing.T) {
	tests := []struct {
		value      any
		constraint string
	}{
		{100, "unknown"},
		{100, "min"},
		{100, "max"},
		{"localhost", "regex"},
		{100, "min=abc"},
		{100, "max=abc"},
		{100, "positive=1"},
		{100, "positiveOrZero=1"},
		{100, "negative=1"},
		{100, "negativeOrZero=1"},
		{"localhost", "notBlank=true"},
		{"localhost", "notEmpty=true"},
		{new(int), "notNil=true"},
		{"localhost", "regex=["},

		{100, "notNil"},
		{100, "notEmpty"},
		{100, "notBlank"},
		{100, "regex=.*"},
		{"localhost", "positive"},
		{"localhost", "negative"},
		{true, "min=1"},
		{true, "max=1"},
		{true, "positive"},
		{"localhost", "min=-1"},
		{[]int{}, "max=-1"},
	}

	for _, item := range tests {
		require.Panics(test, func() {
			validateConstraint(reflect.ValueOf(item.value), "field", item.constraint)
		}, "Value: %v, constraint: %s", item.value, item.constraint)
	}
}

func TestValidationInterfaceConstraints(test *testing.T) {
	port := 8080
	var nilPort *int

	config := struct {
		port    any
		nilPort any
		empty   any
	}{
		port:    &port,
		nilPort: nilPort,
	}

	value := reflect.ValueOf(config)

	require.NotPanics(test, func() {
		validateConstraint(value.FieldByName("port"), "port", "notNil")
		validateConstraint(value.FieldByName("port"), "port", "min=1024")
		validateConstraint(value.FieldByName("nilPort"), "nilPort", "min=1024")
		validateConstraint(value.FieldByName("empty"), "empty", "positive")
	})

	require.Panics(test, func() {
		validateConstraint(value.FieldByName("nilPort"), "nilPort", "notNil")
	})

	require.Panics(test, func() {
		validateConstraint(value.FieldByName("empty"), "empty", "notNil")
	})
}
