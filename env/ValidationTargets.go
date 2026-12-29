package env

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/go-external-config/go/validation"
	refl "github.com/go-jang/go/lang/reflect"
	"github.com/go-jang/go/util/concurrent"
)

type validationTargets struct {
	paths    []string
	values   map[string]func() reflect.Value
	detector *refl.CycleDetector
}

func newValidationTargets() *validationTargets {
	return &validationTargets{
		values:   make(map[string]func() reflect.Value),
		detector: refl.NewCycleDetector()}
}

func (this *validationTargets) put(location validationLocation) {
	if _, exists := this.values[location.path]; !exists {
		this.paths = append(this.paths, location.path)
	}
	this.values[location.path] = location.read
}

func (this *validationTargets) remove(path string) {
	for key := range this.values {
		if key == path || strings.HasPrefix(key, path+".") || strings.HasPrefix(key, path+"[") {
			this.values[key] = nil
		}
	}
}

func (this *validationTargets) validate() {
	for _, path := range this.paths {
		read := this.values[path]
		if read != nil {
			value := read()
			if value.IsValid() && value.Kind() == reflect.Struct {
				this.validateFields(value, path)
			}
		}
	}
}

func (this *validationTargets) validateFields(value reflect.Value, path string) {
	targetType := value.Type()
	for i := 0; i < targetType.NumField(); i++ {
		field := targetType.Field(i)
		tag, present := field.Tag.Lookup(validation.ValidateTag)
		if !present || strings.TrimSpace(tag) == "" {
			continue
		}

		fieldPath := field.Name
		if path != "" {
			fieldPath = path + "." + field.Name
		}

		validation.ValidateField(validationFieldValue(value, i), fieldPath, tag, this.evaluateValidationExpression)
	}
}

func (this *validationTargets) evaluateValidationExpression(value reflect.Value, expression string) any {
	processor := NewExprProcessor(true)
	concurrent.Synchronized(&environmentMu, func() {
		for key, value := range contextVariables {
			processor.Define(key, value)
		}
	})

	processor.Define("$", value.Interface())

	body := expression[2 : len(expression)-1]
	resolved := processor.Process(body)
	return processor.eval(fmt.Sprint(resolved), processor.context)
}
