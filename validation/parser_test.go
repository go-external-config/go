package validation

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseConstraints(test *testing.T) {
	require.Equal(test, []string{"notNil"}, parseConstraints("notNil"))
	require.Equal(test, []string{"notNil", "positive"}, parseConstraints("notNil,positive"))
	require.Equal(test, []string{"notNil", "min=1", "max=100"}, parseConstraints("notNil,min=1,max=100"))
	require.Equal(test, []string{"notNil", "min=1", "max=100"}, parseConstraints(" notNil , min = 1 , max = 100 "))

	require.Equal(test, []string{"min=100ms", "max=5m"}, parseConstraints("min=100ms,max=5m"))
	require.Equal(test, []string{"min=-10", "max=10"}, parseConstraints("min=-10,max=10"))

	require.Equal(test, []string{"regex=^[a-z]+$"}, parseConstraints("regex=^[a-z]+$"))
	require.Equal(test, []string{"regex=^[a-z,]+$", "notBlank"}, parseConstraints("regex='^[a-z,]+$',notBlank"))
	require.Equal(test, []string{"regex=^[a-z]{2,10}$"}, parseConstraints("regex='^[a-z]{2,10}$'"))
	require.Equal(test, []string{`regex=^\d{2,4}$`}, parseConstraints(`regex='^\d{2,4}$'`))
	require.Equal(test, []string{"regex=^a=b$"}, parseConstraints("regex=^a=b$"))
	require.Equal(test, []string{"regex=^ a $"}, parseConstraints("regex='^ a $'"))
	require.Equal(test, []string{"regex="}, parseConstraints("regex=''"))
	require.Equal(test, []string{"regex=^a,b$", "notBlank"}, parseConstraints(" regex = '^a,b$' , notBlank "))

	require.Equal(test, []string{`regex=^"abc"$`}, parseConstraints(`regex=^"abc"$`))
}

func TestParseExpressionConstraints(test *testing.T) {
	require.Equal(test, []string{"#{$ > 0}"}, parseConstraints("#{$ > 0}"))
	require.Equal(test, []string{"#{$ % 2 == 0}"}, parseConstraints("#{$ % 2 == 0}"))
	require.Equal(test, []string{"#{$ in ['tcp', 'udp']}"}, parseConstraints("#{$ in ['tcp', 'udp']}"))
	require.Equal(test, []string{"min=1024", "#{$ % 2 == 0}", "max=65535"}, parseConstraints("min=1024,#{$ % 2 == 0},max=65535"))
	require.Equal(test, []string{"#{$ > 0}", "#{$ < 100}"}, parseConstraints("#{$ > 0}, #{$ < 100}"))
	require.Equal(test, []string{"notNil", "#{$ > 0}"}, parseConstraints(" notNil , #{$ > 0} "))
	require.Equal(test, []string{"#{$ > ${minimum}}"}, parseConstraints("#{$ > ${minimum}}"))
	require.Equal(test, []string{"#{len({a: 1, b: 2}) == 2}"}, parseConstraints("#{len({a: 1, b: 2}) == 2}"))
	require.Equal(test, []string{"#{$ in ['{', '}']}", "notBlank"}, parseConstraints("#{$ in ['{', '}']},notBlank"))
}

func TestParseConstraintsErrors(test *testing.T) {
	tags := []string{
		"",
		" ",
		",",
		",notNil",
		"notNil,",
		"notNil,,positive",
		"notNil, ,positive",
		"notNil positive",
		"notNil;positive",
		"=100",
		"min=",
		"min= ",
		"regex='abc",
		"regex='abc'xyz",
		"#{$ > 0",
		"#{$ > 0}}",
		"#{$ > 0}invalid",
	}

	for _, tag := range tags {
		require.Panics(test, func() {
			parseConstraints(tag)
		}, "Validation tag: %s", tag)
	}
}
