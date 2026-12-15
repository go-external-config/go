package env_test

import (
	"strings"
	"testing"
	"time"

	"github.com/go-external-config/go/env"
	"github.com/stretchr/testify/require"
)

func Test_Env_Value(t *testing.T) {
	env.RegisterPropertySource(env.MapPropertySourceOfMap("value-base", map[string]string{
		"value.key": "value1",
	}))
	env.RegisterPropertySource(env.MapPropertySourceOfMap("value-override", map[string]string{
		"value.key":     "value2",
		"value.int":     "123",
		"value.intExpr": "#{123}",
		"value.servers": "host1,host2,host3",
		"value.slice":   "#{split('prod,live', ',')}",
		"value.time":    "#{5 * time.Second}",
		"value.size":    "#{5 * size.MB}",
	}))

	require.Equal(t, "value2", env.Value[string]("${value.key}"))
	require.Equal(t, "123", env.Value[string]("${value.int}"))
	require.Equal(t, 123, env.Value[int]("${value.int}"))
	require.Equal(t, float32(123), env.Value[float32]("${value.int}"))
	require.Equal(t, float64(123), env.Value[float64]("${value.int}"))
	require.Equal(t, "123", env.Value[string]("${value.intExpr}"))
	require.Equal(t, 123, env.Value[int]("${value.intExpr}"))
	require.Equal(t, float32(123), env.Value[float32]("${value.intExpr}"))
	require.Equal(t, "host1,host2,host3", env.Value[string]("${value.servers}"))
	require.Equal(t, []string{"host1", "host2", "host3"}, env.Value[[]string]("#{split('${value.servers}', ',')}"))
	require.Equal(t, []string{"prod", "live"}, env.Value[[]string]("${value.slice}"))
	require.Equal(t, "[prod live]", env.Value[string]("${value.slice}"))
	require.Equal(t, 5*time.Second, env.Value[time.Duration]("${value.time}"))
	require.Equal(t, 5*1024*1024, env.Value[int]("${value.size}"))

	type Port int
	require.Equal(t, Port(123), env.Value[Port]("${value.intExpr}"))
}

func Test_Env_ConfigurationProperties(t *testing.T) {
	env.RegisterPropertySource(env.MapPropertySourceOfMap("configuration-properties", map[string]string{
		"configuration.db.host":  "localhost",
		"configuration.db.port1": "111",
		"configuration.db.port3": "333",
	}))

	type Port int
	var db struct {
		Host  string
		host  string
		port1 int
		port2 int
		port3 Port
	}

	actual := env.ConfigurationProperties("configuration.db", &db)

	require.Same(t, &db, actual)
	require.Equal(t, "localhost", db.Host)
	require.Equal(t, "localhost", db.host)
	require.Equal(t, 111, db.port1)
	require.Zero(t, db.port2)
	require.Equal(t, Port(333), db.port3)
}

func Test_Env_BindProperties(t *testing.T) {
	env.RegisterPropertySource(env.MapPropertySourceOfMap("bind-properties", map[string]string{
		"bind.db.host":  "localhost",
		"bind.db.port1": "111",
		"bind.db.port3": "333",
	}))

	type Port int
	var db struct {
		Host  string `value:"${bind.db.host}"`
		host  string `value:"${bind.db.host}"`
		port1 int    `value:"${bind.db.port1}"`
		port2 int    `value:"${bind.db.port2:0}"`
		port3 Port   `value:"${bind.db.port3}"`
	}

	actual := env.BindProperties(&db)

	require.Same(t, &db, actual)
	require.Equal(t, "localhost", db.Host)
	require.Equal(t, "localhost", db.host)
	require.Equal(t, 111, db.port1)
	require.Zero(t, db.port2)
	require.Equal(t, Port(333), db.port3)
}

func Test_Env_MatchesProfiles(t *testing.T) {
	profiles := env.ActiveProfiles()
	t.Cleanup(func() {
		env.SetActiveProfiles(strings.Join(profiles, ","))
	})

	env.SetActiveProfiles("test,hsqldb")

	require.True(t, env.MatchesProfiles())
	require.True(t, env.MatchesProfiles("test"))
	require.True(t, env.MatchesProfiles("hsqldb"))
	require.True(t, env.MatchesProfiles("!prod"))
	require.False(t, env.MatchesProfiles("prod"))
	require.False(t, env.MatchesProfiles("qa"))

	require.True(t, env.MatchesProfiles("test & hsqldb"))
	require.True(t, env.MatchesProfiles("(test & hsqldb) | prod"))
	require.False(t, env.MatchesProfiles("prod & hsqldb"))
	require.True(t, env.MatchesProfiles("prod | hsqldb"))
	require.False(t, env.MatchesProfiles("prod | qa"))
	require.True(t, env.MatchesProfiles("prod", "hsqldb"))
}

func Test_Env_ConfigurationPropertiesMap(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("map-scalars", `
mapScalars:
  labels:
    Live: realtime
    Meta: metadata
  limits:
    Live: 100
    Meta: 10
`))

	var config struct {
		labels map[string]string
		limits map[string]int
	}

	env.ConfigurationProperties("mapScalars", &config)

	require.Equal(t, map[string]string{"Live": "realtime", "Meta": "metadata"}, config.labels)
	require.Equal(t, map[string]int{"Live": 100, "Meta": 10}, config.limits)
}

func Test_Env_ConfigurationPropertiesMapOfStructs(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("map-structs", `
mapStructs:
  values:
    Live:
      queueSize: 100
      messageTimeout: '#{time.Second}'
    Meta:
      queueSize: 10
      messageTimeout: '#{5 * time.Minute}'
  pointers:
    Arch:
      queueSize: 200
      messageTimeout: '#{2 * time.Second}'
`))

	type MessageType struct {
		queueSize      int
		messageTimeout time.Duration
	}

	var config struct {
		values   map[string]MessageType
		pointers map[string]*MessageType
	}

	env.ConfigurationProperties("mapStructs", &config)

	require.Equal(t, map[string]MessageType{
		"Live": {queueSize: 100, messageTimeout: time.Second},
		"Meta": {queueSize: 10, messageTimeout: 5 * time.Minute},
	}, config.values)

	require.Equal(t, map[string]*MessageType{
		"Arch": {queueSize: 200, messageTimeout: 2 * time.Second},
	}, config.pointers)
}

func Test_Env_ConfigurationPropertiesMapMerge(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("map-merge-base", `
mapMerge:
  messageTypes:
    Live:
      queueSize: 100
      messageTimeout: '#{time.Second}'
    Meta:
      queueSize: 10
      messageTimeout: '#{5 * time.Minute}'
`))

	env.RegisterPropertySource(env.NewYamlPropertySource("map-merge-override", `
mapMerge:
  messageTypes:
    Meta:
      queueSize: 20
    Arch:
      queueSize: 200
      messageTimeout: '#{2 * time.Second}'
`))

	type MessageType struct {
		queueSize      int
		messageTimeout time.Duration
	}

	var config struct {
		messageTypes map[string]*MessageType
	}

	env.ConfigurationProperties("mapMerge", &config)

	require.Equal(t, map[string]*MessageType{
		"Live": {queueSize: 100, messageTimeout: time.Second},
		"Meta": {queueSize: 20, messageTimeout: 5 * time.Minute},
		"Arch": {queueSize: 200, messageTimeout: 2 * time.Second},
	}, config.messageTypes)
}

func Test_Env_ConfigurationPropertiesMapDefaults(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("map-defaults", `
mapDefaults:
  limits:
    Live: 200
  values:
    Live:
      queueSize: 200
  pointers:
    Live:
      queueSize: 300
`))

	type MessageType struct {
		queueSize      int
		messageTimeout time.Duration
	}

	live := &MessageType{queueSize: 100, messageTimeout: time.Second}

	config := struct {
		limits   map[string]int
		values   map[string]MessageType
		pointers map[string]*MessageType
	}{
		limits: map[string]int{"Live": 100, "Meta": 10},
		values: map[string]MessageType{
			"Live": {queueSize: 100, messageTimeout: time.Second},
			"Meta": {queueSize: 10, messageTimeout: 5 * time.Minute},
		},
		pointers: map[string]*MessageType{
			"Live": live,
			"Meta": {queueSize: 10, messageTimeout: 5 * time.Minute},
		},
	}

	env.ConfigurationProperties("mapDefaults", &config)

	require.Equal(t, map[string]int{"Live": 200, "Meta": 10}, config.limits)

	require.Equal(t, map[string]MessageType{
		"Live": {queueSize: 200, messageTimeout: time.Second},
		"Meta": {queueSize: 10, messageTimeout: 5 * time.Minute},
	}, config.values)

	require.Equal(t, map[string]*MessageType{
		"Live": {queueSize: 300, messageTimeout: time.Second},
		"Meta": {queueSize: 10, messageTimeout: 5 * time.Minute},
	}, config.pointers)

	require.Same(t, live, config.pointers["Live"])
}

func Test_Env_ConfigurationPropertiesSlice(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("slice-scalars", `
sliceScalars:
  names:
    - Live
    - Arch
    - Meta
  ports:
    - 9011
    - 9012
    - 9013
  durations:
    - '#{time.Second}'
    - '#{5 * time.Minute}'
`))

	var config struct {
		names     []string
		ports     []int
		durations []time.Duration
	}

	env.ConfigurationProperties("sliceScalars", &config)

	require.Equal(t, []string{"Live", "Arch", "Meta"}, config.names)
	require.Equal(t, []int{9011, 9012, 9013}, config.ports)
	require.Equal(t, []time.Duration{time.Second, 5 * time.Minute}, config.durations)
}

func Test_Env_ConfigurationPropertiesSliceOfStructs(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("slice-structs", `
sliceStructs:
  values:
    - host: localhost
      port: 9011
    - host: remotehost
      port: 9012
  pointers:
    - host: localhost
      port: 9013
    - host: remotehost
      port: 9014
`))

	type Client struct {
		host string
		port int
	}

	var config struct {
		values   []Client
		pointers []*Client
	}

	env.ConfigurationProperties("sliceStructs", &config)

	require.Equal(t, []Client{
		{host: "localhost", port: 9011},
		{host: "remotehost", port: 9012},
	}, config.values)

	require.Equal(t, []*Client{
		{host: "localhost", port: 9013},
		{host: "remotehost", port: 9014},
	}, config.pointers)
}

func Test_Env_ConfigurationPropertiesSliceReplacement(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("slice-replacement-base", `
sliceReplacement:
  defaultPort: 9010
  names:
    - Live
    - Arch
    - Meta
  clients:
    - host: localhost
      port: 9011
    - host: remotehost
      port: 9012
`))

	env.RegisterPropertySource(env.NewYamlPropertySource("slice-replacement-override", `
sliceReplacement:
  names:
    - Meta
  clients:
    - port: '${sliceReplacement.defaultPort}'
`))

	type Client struct {
		host string
		port int
	}

	var config struct {
		names   []string
		clients []Client
	}

	env.ConfigurationProperties("sliceReplacement", &config)

	require.Equal(t, []string{"Meta"}, config.names)
	require.Equal(t, []Client{{port: 9010}}, config.clients)
}

func Test_Env_ConfigurationPropertiesDirectSlice(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("direct-slice-base", `
directSlice:
  names:
    - Live
    - Arch
  ports: '#{split("9011,9012", ",")}'
`))

	env.RegisterPropertySource(env.NewYamlPropertySource("direct-slice-override", `
directSlice:
  names: '#{split("Meta,Arch", ",")}'
  ports:
    - 9013
    - 9014
`))

	var config struct {
		names []string
		ports []int
	}

	env.ConfigurationProperties("directSlice", &config)

	require.Equal(t, []string{"Meta", "Arch"}, config.names)
	require.Equal(t, []int{9013, 9014}, config.ports)
}

func Test_Env_ConfigurationPropertiesEmptySlice(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("empty-slice-base", `
emptySlice:
  names:
    - Live
    - Arch
  ports:
    - 9011
    - 9012
`))

	env.RegisterPropertySource(env.NewYamlPropertySource("empty-slice-override", `
emptySlice:
  names: []
  ports: []
`))

	config := struct {
		names []string
		ports []int
	}{
		names: []string{"Meta"},
	}

	env.ConfigurationProperties("emptySlice", &config)

	require.Equal(t, []string{}, config.names)
	require.Equal(t, []int{}, config.ports)
}

func Test_Env_ConfigurationPropertiesCollectionDefaults(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("collection-defaults", `
collectionDefaults:
  configured:
    - Meta
`))

	config := struct {
		configured []string
		names      []string
		ports      []int
		limits     map[string]int
		labels     map[string]string
	}{
		configured: []string{"Live", "Arch"},
		names:      []string{"Live", "Arch"},
		limits:     map[string]int{"Live": 100},
	}

	env.ConfigurationProperties("collectionDefaults", &config)

	require.Equal(t, []string{"Meta"}, config.configured)
	require.Equal(t, []string{"Live", "Arch"}, config.names)
	require.Equal(t, map[string]int{"Live": 100}, config.limits)
	require.Nil(t, config.ports)
	require.Nil(t, config.labels)
}

func Test_Env_ConfigurationPropertiesSparseSlice(t *testing.T) {
	env.RegisterPropertySource(env.MapPropertySourceOfMap("sparse-slice", map[string]string{
		"sparseSlice.names[0]": "Live",
		"sparseSlice.names[2]": "Meta",
	}))

	var config struct {
		names []string
	}

	require.Panics(t, func() {
		env.ConfigurationProperties("sparseSlice", &config)
	})
}

func Test_Env_ConfigurationPropertiesNestedStruct(t *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("nested-struct", `
nestedStruct:
  host: remotehost
  client:
    host: remotehost
    port: 9011
  pointer:
    host: remotehost
    port: 9012
  nilPointer:
    host: remotehost
    port: 9013
`))

	type Client struct {
		host string
		port int
	}

	pointer := &Client{host: "localhost", port: 8080}

	config := struct {
		host       string
		client     Client
		pointer    *Client
		nilPointer *Client
	}{
		client:  Client{host: "localhost", port: 8080},
		pointer: pointer,
	}

	env.ConfigurationProperties("nestedStruct", &config)

	require.Equal(t, "remotehost", config.host)
	require.Equal(t, Client{host: "localhost", port: 8080}, config.client)
	require.Equal(t, &Client{host: "localhost", port: 8080}, config.pointer)
	require.Same(t, pointer, config.pointer)
	require.Nil(t, config.nilPointer)
}
