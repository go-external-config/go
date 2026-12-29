package validation

import (
	"strings"

	"github.com/go-jang/go/lang"
	"github.com/go-jang/go/util/regex"
)

const constraintNamePattern = `[a-zA-Z]\w*`
const constraintQuotedPattern = `'(?:\\.|[^'\\])*'`
const constraintArgumentPattern = `[^,'\s](?:[^,']*[^,'\s])?`
const constraintValuePattern = `(?:` + constraintQuotedPattern + `|` + constraintArgumentPattern + `)`
const constraintPattern = constraintNamePattern + `(?:\s*=\s*` + constraintValuePattern + `)?`
const expressionPattern = `\#\{(?P<expr>(?:\{[^{}]*\}|[^{}])*)\}`
const constraintDelimiterPattern = `\s*(?:,|\z)`
const validationPattern = `\s*(?P<constraint>` + expressionPattern + `|` + constraintPattern + `)` + constraintDelimiterPattern

func parseConstraints(tag string) []string {
	tag = strings.TrimSpace(tag)
	lang.Assert(tag != "", "Empty validation tag")
	lang.Assert(!strings.HasSuffix(tag, ","), "Unexpected trailing comma in validation tag '%s'", tag)

	var constraints []string
	processor := regex.PatternProcessorOf(validationPattern)
	processor.OverrideResolve(func(match *regex.Match, super func(*regex.Match) any) any {
		constraints = append(constraints, parseConstraint(match.NamedGroup("constraint").Value()))
		return ""
	})
	processor.OverrideResolveUnmatched(func(snippet string, super func(string) string) string {
		lang.Assert(false, "Unexpected content '%s' in validation tag '%s'", snippet, tag)
		return ""
	})
	processor.ProcessRecursive(tag, false)
	return constraints
}

func parseConstraint(constraint string) string {
	constraint = strings.TrimSpace(constraint)
	if strings.HasPrefix(constraint, "#{") {
		return constraint
	}

	name, argument, hasArgument := strings.Cut(constraint, "=")
	name = strings.TrimSpace(name)
	if !hasArgument {
		return name
	}

	argument = strings.TrimSpace(argument)
	if strings.HasPrefix(argument, "'") {
		argument = argument[1 : len(argument)-1]
	}
	return name + "=" + argument
}
