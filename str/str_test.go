package str_test

import (
	"testing"
	"time"

	"github.com/go-external-config/go/str"
	"github.com/stretchr/testify/require"
)

func Test_Parse(t *testing.T) {
	t.Run("parse string as different values'", func(t *testing.T) {
		value := "123"

		require.Equal(t, int(123), str.Parse[int](value))
		require.Equal(t, int8(123), str.Parse[int8](value))
		require.Equal(t, int16(123), str.Parse[int16](value))
		require.Equal(t, int32(123), str.Parse[int32](value))
		require.Equal(t, int64(123), str.Parse[int64](value))
		require.Equal(t, uint(123), str.Parse[uint](value))
		require.Equal(t, uint8(123), str.Parse[uint8](value))
		require.Equal(t, uint16(123), str.Parse[uint16](value))
		require.Equal(t, uint32(123), str.Parse[uint32](value))
		require.Equal(t, uint64(123), str.Parse[uint64](value))
		require.Equal(t, float32(123), str.Parse[float32](value))
		require.Equal(t, float64(123), str.Parse[float64](value))
		require.Equal(t, "123", str.Parse[string](value))
		type Port int8
		require.Equal(t, Port(123), str.Parse[Port](value))
		require.Equal(t, true, str.Parse[bool]("true"))
	})
}

func TestParseDuration(test *testing.T) {
	require.Equal(test, 100*time.Millisecond, str.Parse[time.Duration]("100ms"))
	require.Equal(test, 1500*time.Millisecond, str.Parse[time.Duration]("1.5s"))
	require.Equal(test, 2*time.Hour+30*time.Minute, str.Parse[time.Duration]("2h30m"))
	require.Equal(test, -5*time.Second, str.Parse[time.Duration]("-5s"))
	require.Equal(test, time.Duration(0), str.Parse[time.Duration]("0"))

	require.Panics(test, func() {
		str.Parse[time.Duration]("100")
	})
	require.Panics(test, func() {
		str.Parse[time.Duration]("invalid")
	})

	require.Equal(test, int64(100), str.Parse[int64]("100"))
}

func Test_ReplaceChars(t *testing.T) {
	t.Run("replace characters in a string'", func(t *testing.T) {
		rules := map[rune]rune{
			'.': '_',
			'[': '_',
			']': '_',
			'-': 0, // delete
		}
		require.Equal(t, "FOO_BARBAZ", str.ReplaceChars("foo.bar-baz", rules))
		require.Equal(t, "A_B_CD", str.ReplaceChars("a[b]c-d", rules))
	})
}
