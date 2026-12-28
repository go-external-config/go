package env_test

import (
	"net/http"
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

	actual := env.ConfigurationProperties(&db, "configuration.db")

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

	env.ConfigurationProperties(&config, "mapScalars")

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

	env.ConfigurationProperties(&config, "mapStructs")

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

	env.ConfigurationProperties(&config, "mapMerge")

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

	env.ConfigurationProperties(&config, "mapDefaults")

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

	env.ConfigurationProperties(&config, "sliceScalars")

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

	env.ConfigurationProperties(&config, "sliceStructs")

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

	env.ConfigurationProperties(&config, "sliceReplacement")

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

	env.ConfigurationProperties(&config, "directSlice")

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

	env.ConfigurationProperties(&config, "emptySlice")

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

	env.ConfigurationProperties(&config, "collectionDefaults")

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
		env.ConfigurationProperties(&config, "sparseSlice")
	})
}

func Test_Env_ConfigurationPropertiesNestedStruct(test *testing.T) {
	type Server struct {
		host string
		Port int
	}

	type Config struct {
		Server Server
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("nestedStruct", map[string]string{
		"test.nestedStruct.server.host": "localhost",
		"test.nestedStruct.server.port": "8080",
	}))

	config := env.ConfigurationProperties(&Config{}, "test.nestedStruct")

	require.Equal(test, "localhost", config.Server.host)
	require.Equal(test, 8080, config.Server.Port)
}

func Test_Env_ConfigurationPropertiesNestedPointer(test *testing.T) {
	type Server struct {
		host string
		port int
	}

	type Config struct {
		server *Server
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("nestedPointer", map[string]string{
		"test.nestedPointer.server.host": "localhost",
		"test.nestedPointer.server.port": "8080",
	}))

	config := env.ConfigurationProperties(&Config{}, "test.nestedPointer")

	require.NotNil(test, config.server)
	require.Equal(test, "localhost", config.server.host)
	require.Equal(test, 8080, config.server.port)
}

func Test_Env_ConfigurationPropertiesNestedPointerDefaults(test *testing.T) {
	type Server struct {
		host string
		port int
	}

	type Config struct {
		server *Server
	}

	server := &Server{host: "localhost", port: 8080}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("nestedPointerDefaults", map[string]string{
		"test.nestedPointerDefaults.server.port": "9090",
	}))

	config := env.ConfigurationProperties(&Config{server: server}, "test.nestedPointerDefaults")

	require.Same(test, server, config.server)
	require.Equal(test, "localhost", config.server.host)
	require.Equal(test, 9090, config.server.port)
}

func Test_Env_ConfigurationPropertiesUnspecifiedNestedProperties(test *testing.T) {
	type Server struct {
		host string
		port int
	}

	type Config struct {
		primary   Server
		secondary *Server
		backup    *Server
	}

	secondary := &Server{host: "secondary", port: 8081}

	config := &Config{
		primary:   Server{host: "primary", port: 8080},
		secondary: secondary,
	}

	env.ConfigurationProperties(config, "test.unspecifiedNestedProperties")

	require.Equal(test, Server{host: "primary", port: 8080}, config.primary)
	require.Same(test, secondary, config.secondary)
	require.Equal(test, Server{host: "secondary", port: 8081}, *config.secondary)
	require.Nil(test, config.backup)
}

func Test_Env_ConfigurationPropertiesUnknownNestedProperties(test *testing.T) {
	type Server struct {
		host string
		port int
	}

	type Config struct {
		server *Server
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("unknownNestedProperties", map[string]string{
		"test.unknownNestedProperties.server.unknown": "value",
	}))

	config := env.ConfigurationProperties(&Config{}, "test.unknownNestedProperties")

	require.Nil(test, config.server)
}

func Test_Env_ConfigurationPropertiesRecursiveStruct(test *testing.T) {
	type Node struct {
		name string
		next *Node
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("recursiveStruct", map[string]string{
		"test.recursiveStruct.name":           "first",
		"test.recursiveStruct.next.name":      "second",
		"test.recursiveStruct.next.next.name": "third",
	}))

	node := env.ConfigurationProperties(&Node{}, "test.recursiveStruct")

	require.Equal(test, "first", node.name)
	require.NotNil(test, node.next)
	require.Equal(test, "second", node.next.name)
	require.NotNil(test, node.next.next)
	require.Equal(test, "third", node.next.next.name)
	require.Nil(test, node.next.next.next)
}

func Test_Env_ConfigurationPropertiesCircularReference(test *testing.T) {
	type Node struct {
		name string
		next *Node
	}

	node := &Node{name: "original"}
	node.next = node

	env.RegisterPropertySource(env.MapPropertySourceOfMap("circularReference", map[string]string{
		"test.circularReference.name": "updated",
	}))

	env.ConfigurationProperties(node, "test.circularReference")

	require.Equal(test, "updated", node.name)
	require.Same(test, node, node.next)
}

func Test_Env_ConfigurationPropertiesNestedCollections(test *testing.T) {
	type Server struct {
		host string
		port int
	}

	type Network struct {
		profiles []string
		servers  map[string]*Server
	}

	type Config struct {
		network *Network
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("nestedCollections", map[string]string{
		"test.nestedCollections.network.profiles[0]":          "prod",
		"test.nestedCollections.network.profiles[1]":          "live",
		"test.nestedCollections.network.servers.primary.host": "localhost",
		"test.nestedCollections.network.servers.primary.port": "8080",
		"test.nestedCollections.network.servers.backup.host":  "remotehost",
		"test.nestedCollections.network.servers.backup.port":  "9090",
	}))

	config := env.ConfigurationProperties(&Config{}, "test.nestedCollections")

	require.NotNil(test, config.network)
	require.Equal(test, []string{"prod", "live"}, config.network.profiles)
	require.Len(test, config.network.servers, 2)
	require.Equal(test, &Server{host: "localhost", port: 8080}, config.network.servers["primary"])
	require.Equal(test, &Server{host: "remotehost", port: 9090}, config.network.servers["backup"])
}

func Test_Env_ConfigurationPropertiesNestedCollectionElements(test *testing.T) {
	type Endpoint struct {
		host string
		port int
	}

	type Server struct {
		endpoint *Endpoint
	}

	type Config struct {
		servers map[string]*Server
		clients []*Server
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("nestedCollectionElements", map[string]string{
		"test.nestedCollectionElements.servers.primary.endpoint.host": "localhost",
		"test.nestedCollectionElements.servers.primary.endpoint.port": "8080",
		"test.nestedCollectionElements.clients[0].endpoint.host":      "remotehost",
		"test.nestedCollectionElements.clients[0].endpoint.port":      "9090",
	}))

	config := env.ConfigurationProperties(&Config{}, "test.nestedCollectionElements")

	require.Len(test, config.servers, 1)
	require.Len(test, config.clients, 1)
	require.Equal(test, &Server{endpoint: &Endpoint{host: "localhost", port: 8080}}, config.servers["primary"])
	require.Equal(test, &Server{endpoint: &Endpoint{host: "remotehost", port: 9090}}, config.clients[0])
}

func Test_Env_ConfigurationPropertiesNestedExpressions(test *testing.T) {
	type Server struct {
		host       string
		bufferSize int
	}

	type Config struct {
		server *Server
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("nestedExpressions", map[string]string{
		"test.nestedExpressions.host":              "localhost",
		"test.nestedExpressions.server.host":       "${test.nestedExpressions.host}",
		"test.nestedExpressions.server.bufferSize": "#{16 * 1024 * 1024}",
	}))

	config := env.ConfigurationProperties(&Config{}, "test.nestedExpressions")

	require.NotNil(test, config.server)
	require.Equal(test, "localhost", config.server.host)
	require.Equal(test, 16*1024*1024, config.server.bufferSize)
}

func Test_Env_ConfigurationProperties_Interface(test *testing.T) {
	type Server struct {
		host string
		port int
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("interface-binding", map[string]string{
		"interfaceBinding.Primary.host":   "localhost",
		"interfaceBinding.Primary.port":   "8080",
		"interfaceBinding.secondary.host": "remotehost",
		"interfaceBinding.secondary.port": "9090",
	}))

	primary := &Server{}
	secondary := &Server{}

	config := struct {
		Primary   any
		secondary any
	}{
		Primary:   primary,
		secondary: secondary,
	}

	env.ConfigurationProperties(&config, "interfaceBinding")

	require.Same(test, primary, config.Primary)
	require.Same(test, secondary, config.secondary)
	require.Equal(test, &Server{host: "localhost", port: 8080}, primary)
	require.Equal(test, &Server{host: "remotehost", port: 9090}, secondary)
}

func Test_Env_ConfigurationProperties_InterfaceDefaults(test *testing.T) {
	type Server struct {
		host string
		port int
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("interface-defaults", map[string]string{
		"interfaceDefaults.server.port": "9090",
	}))

	server := &Server{host: "localhost", port: 8080}

	config := struct {
		server any
	}{
		server: server,
	}

	env.ConfigurationProperties(&config, "interfaceDefaults")

	require.Same(test, server, config.server)
	require.Equal(test, "localhost", server.host)
	require.Equal(test, 9090, server.port)
}

func Test_Env_ConfigurationProperties_NilInterface(test *testing.T) {
	type Server struct {
		host string
		port int
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("nil-interface", map[string]string{
		"nilInterface.primary.host":   "localhost",
		"nilInterface.secondary.host": "remotehost",
	}))

	var server *Server

	config := struct {
		primary   any
		secondary any
	}{
		secondary: server,
	}

	env.ConfigurationProperties(&config, "nilInterface")

	require.Nil(test, config.primary)
	require.IsType(test, (*Server)(nil), config.secondary)
	require.Nil(test, config.secondary)
}

func Test_Env_ConfigurationProperties_UnsupportedInterfaceContents(test *testing.T) {
	type Server struct {
		host string
		port int
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("unsupported-interface", map[string]string{
		"unsupportedInterface.server.port":   "9090",
		"unsupportedInterface.scalar.value":  "200",
		"unsupportedInterface.labels.Live":   "updated",
		"unsupportedInterface.names[0]":      "updated",
		"unsupportedInterface.pointer.value": "200",
	}))

	value := 100

	config := struct {
		server  any
		scalar  any
		labels  any
		names   any
		pointer any
	}{
		server:  Server{host: "localhost", port: 8080},
		scalar:  100,
		labels:  map[string]string{"Live": "original"},
		names:   []string{"original"},
		pointer: &value,
	}

	env.ConfigurationProperties(&config, "unsupportedInterface")

	require.Equal(test, Server{host: "localhost", port: 8080}, config.server)
	require.Equal(test, 100, config.scalar)
	require.Equal(test, map[string]string{"Live": "original"}, config.labels)
	require.Equal(test, []string{"original"}, config.names)
	require.Same(test, &value, config.pointer)
	require.Equal(test, 100, value)
}

func Test_Env_ConfigurationProperties_NestedInterfaces(test *testing.T) {
	type Endpoint struct {
		host string
		port int
	}

	type Server struct {
		endpoint any
	}

	env.RegisterPropertySource(env.MapPropertySourceOfMap("nested-interfaces", map[string]string{
		"nestedInterfaces.server.endpoint.host": "localhost",
		"nestedInterfaces.server.endpoint.port": "8080",
	}))

	endpoint := &Endpoint{}
	server := &Server{endpoint: endpoint}

	config := struct {
		server any
	}{
		server: server,
	}

	env.ConfigurationProperties(&config, "nestedInterfaces")

	require.Same(test, server, config.server)
	require.Same(test, endpoint, server.endpoint)
	require.Equal(test, &Endpoint{host: "localhost", port: 8080}, endpoint)
}

func Test_Env_ConfigurationProperties_HttpClient(test *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("http-client", `
httpClientBinding:
  timeout: '#{30 * time.Second}'
  transport:
    maxIdleConns: 100
    maxIdleConnsPerHost: 10
    idleConnTimeout: '#{90 * time.Second}'

componentBinding:
  httpClient:
    timeout: '#{120 * time.Second}'
    transport:
      maxIdleConnsPerHost: 50
`))

	transport := &http.Transport{}

	client := env.ConfigurationProperties(&http.Client{Transport: transport}, "httpClientBinding", "componentBinding.httpClient")

	require.Same(test, transport, client.Transport)
	require.Equal(test, 120*time.Second, client.Timeout)
	require.Equal(test, 100, transport.MaxIdleConns)
	require.Equal(test, 50, transport.MaxIdleConnsPerHost)
	require.Equal(test, 90*time.Second, transport.IdleConnTimeout)
}

func Test_Env_ConfigurationPropertiesMultiplePrefixes(test *testing.T) {
	env.RegisterPropertySource(env.NewYamlPropertySource("multiple-prefixes", `
multiplePrefixes:
  base:
    host: localhost
    port: 9010
    timeout: '#{30 * time.Second}'
    names:
      - Live
      - Arch
    limits:
      Live: 100
      Meta: 10
    server:
      host: localhost
      port: 9011
  override:
    port: 9020
    names:
      - Meta
    limits:
      Meta: 20
      Arch: 200
    server:
      port: 9021
  component:
    port: 9030
    limits:
      Live: 300
`))

	type Server struct {
		host string
		port int
	}

	var config struct {
		host    string
		port    int
		timeout time.Duration
		names   []string
		limits  map[string]int
		server  *Server
	}

	actual := env.ConfigurationProperties(&config, "multiplePrefixes.base", "multiplePrefixes.override", "multiplePrefixes.component")

	require.Same(test, &config, actual)
	require.Equal(test, "localhost", config.host)
	require.Equal(test, 9030, config.port)
	require.Equal(test, 30*time.Second, config.timeout)
	require.Equal(test, []string{"Meta"}, config.names)
	require.Equal(test, map[string]int{"Live": 300, "Meta": 20, "Arch": 200}, config.limits)
	require.Equal(test, &Server{host: "localhost", port: 9021}, config.server)
}

func Test_Env_ConfigurationPropertiesWithoutPrefixes(test *testing.T) {
	config := struct {
		host string
		port int
	}{
		host: "localhost",
		port: 9010,
	}

	actual := env.ConfigurationProperties(&config)

	require.Same(test, &config, actual)
	require.Equal(test, "localhost", config.host)
	require.Equal(test, 9010, config.port)
}
