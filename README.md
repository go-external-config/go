# go-external-config

[![Go Reference](https://pkg.go.dev/badge/github.com/go-external-config/go.svg)](https://pkg.go.dev/github.com/go-external-config/go)
[![Release](https://img.shields.io/github/v/release/go-external-config/go)](https://github.com/go-external-config/go/releases)

go-external-config lets you externalize your configuration so that you can work with the same application code in different environments. You can use a variety of external configuration sources including properties files, YAML files, environment variables, and command-line arguments.

Property values can be injected directly into your code by using the `env.Value` function, or be bound to structured objects through `env.ConfigurationProperties`

go-external-config uses a very particular `PropertySource` order that is designed to allow sensible overriding of values. Later property sources can override the values defined in earlier ones.

Sources are considered in the following order:

1. Config data (such as application.properties files).
2. OS environment variables.
3. Command line arguments.

Config data files are considered in the following order:

1. Application properties (application.properties and YAML variants).
2. Profile-specific application properties (application-{profile}.properties and YAML variants).

> It is recommended to stick with one format for your entire application. If you have configuration files with both .properties and YAML format in the same location, .properties takes precedence.

To provide a concrete example, suppose you develop a component that uses a name property, as shown in the following example:

```go
name := env.Value[string]("${name}")
```

For container-managed beans, use the `value` field tag, see [go-beans](https://github.com/go-beans/go)

```go
name string `value:"${name}"`
```

## Accessing Command Line Properties

By default, go-external-config converts any command line option arguments (that is, arguments starting with `--` (or `-`), such as `--server.port=9000`) to a property and adds them to the `Environment`. As mentioned previously, command line properties always take precedence over file-based property sources.

## External Application Properties

go-external-config will automatically find and load `application.properties` and `application.yaml` files from the following locations when your application starts:

1. The current directory
2. The `config/` subdirectory in the current directory

The list is ordered by precedence (with values from lower items overriding earlier ones). Documents from the loaded files are added as `PropertySource` instances to the `Environment`.

If you do not like application as the configuration file name, you can switch to another file name by specifying a `config.name` property (or `CONFIG_NAME` environment variable). For example, to look for `myproject.properties` and `myproject.yaml` files you can run your application as follows:

```bash
go run ./cmd/myproject/ --config.name=myproject
```

You can also refer to an explicit location by using the `config.location` property (or `CONFIG_LOCATION` environment variable). This property accepts a comma-separated list of one or more locations to check.

The following example shows how to specify two distinct files:

```bash
go run ./cmd/myproject/ --config.location=\
  default.properties,\
  override.properties
```

> Locations are optional and application will not fail if they do not exist.

If `config.location` contains directories (as opposed to files), they should end in `/`. At runtime they will be appended with the names generated from `config.name` before being loaded. Files specified in `config.location` are imported directly.

> Both directory and file location values are also expanded to check for profile-specific files. For example, if you have a `config.location` of `myconfig.properties`, you will also find appropriate `myconfig-<profile>.properties` files are loaded.

In most situations, each `config.location` item you add will reference a single file or directory. Locations are processed in the order that they are defined and later ones can override the values of earlier ones.

If you have a complex location setup, and you use profile-specific configuration files, you may need to provide further hints so that go-external-config knows how they should be grouped. A location group is a collection of locations that are all considered at the same level. Items within a location group should be separated with `;`. See the example in the Profile Specific Files section for more details.

Locations configured by using `config.location` replace the default locations. If you prefer to add additional locations, rather than replacing them, you can use `config.additional-location` property (or `CONFIG_ADDITIONALLOCATION` environment variable). Properties loaded from additional locations can override those in the default locations but not those in `config.location`.

This search ordering lets you specify default values in one configuration file and then selectively override those values in another. You can provide default values for your application in `application.properties` (or whatever other basename you choose with `config.name`) in one of the default locations. These default values can then be overridden at runtime with a different file located in one of the custom locations.

## Profile Specific Files

As well as `application` property files, go-external-config will also attempt to load profile-specific files using the naming convention `application-{profile}`. For example, if your application activates a profile named `prod` and uses YAML files, then both `application.yaml` and `application-prod.yaml` will be considered.

Profile-specific properties are loaded from the same locations as standard `application.properties`, with profile-specific files always overriding the non-specific ones. If several profiles are specified, a last-wins strategy applies. For example, if profiles `prod,live` are specified by the `profiles.active` property (or `PROFILES_ACTIVE` environment variable), values in `application-prod.properties` can be overridden by those in `application-live.properties`.

The last-wins strategy applies at the location group level. A `config.location` of `cfg/,ext/` will not have the same override rules as `cfg/;ext/`.
For example, continuing our prod,live example above, we might have the following files:

```
cfg
  application-live.properties
ext
  application-live.properties
  application-prod.properties
```

When we have a `config.location` of `cfg/,ext/` we process all `cfg` files before all `ext` files:

```
cfg/application-live.properties
ext/application-prod.properties
ext/application-live.properties
```

When we have `cfg/;ext/` instead (with a `;` delimiter) we process `cfg` and `ext` at the same level:

```
ext/application-prod.properties
cfg/application-live.properties
ext/application-live.properties
```

## Importing Additional Data

Application properties may import further config data from other locations using the `config.import` property. Imports are processed as they are discovered, and are treated as additional documents inserted immediately below the one that declares the import.

For example, you might have the following in your `application.properties` file:

```properties
application.name=myapp
config.import=dev.properties
```

This will trigger the import of a `dev.properties` file in current directory (if such a file exists). Values from the imported `dev.properties` will take precedence over the file that triggered the import. In the above example, the `dev.properties` could redefine `application.name` to a different value.

An import will only be imported once no matter how many times it is declared.

### Using “Fixed” and “Import Relative” Locations

Imports may be specified as _fixed_ or _import relative_ locations. A fixed location always resolves to the same underlying resource, regardless of where the `config.import` property is declared. An import relative location resolves relative to the file that declares the config.import property.

A location starting with a forward slash (`/`) is considered fixed. All other locations are considered import relative.

As an example, say we have a `/demo` directory containing our application file. We might add a `/demo/application.properties` file with the following content:

```properties
config.import=core/core.properties
```

This is an import relative location and so will attempt to load the file `/demo/core/core.properties` if it exists.

If `/demo/core/core.properties` has the following content:

```properties
config.import=extra/extra.properties
```

It will attempt to load `/demo/core/extra/extra.properties`. The `extra/extra.properties` is relative to `/demo/core/core.properties` so the full directory is `/demo/core/` + `extra/extra.properties`.

### Property Ordering

The order an import is defined inside a single document within the properties/yaml file does not matter. For instance, the two examples below produce the same result:

```properties
config.import=my.properties
my.property=value
```

and

```properties
my.property=value
config.import=my.properties
```

In both of the above examples, the values from the `my.properties` file will take precedence over the file that triggered its import.

Several locations can be specified under a single `config.import` key. Locations will be processed in the order that they are defined, with later imports taking precedence.

> Profile resolution does not happen for import. The example above would import direct resource `my.properties` and no `my-<profile>.properties` variants. Directory import is not supported.

### Importing Extensionless Files

Some cloud platforms cannot add a file extension to volume mounted files. To import these extensionless files, you need to give go-external-config a hint so that it knows how to load them. You can do this by putting an extension hint in square brackets.

For example, suppose you have a `/etc/config/myconfig` file that you wish to import as yaml. You can import it from your `application.properties` using the following:

```properties
config.import=/etc/config/myconfig[.yaml]
```

### Logging

`go-external-config` uses Go's standard `log/slog` API. Logging levels
are controlled by the application's `slog` configuration.

Enable `INFO` logging to see which configuration files were loaded. (See also [go-log4g](https://github.com/go-log4g/core))

### Testing

Go runs tests with the package directory as the working directory rather
than the module root. `go-external-config` automatically detects the Go test runner and
locates the module root by searching parent directories for `go.mod`.

When running tests, default configuration is looked up in:

1. The module directory
2. The `config/` subdirectory of the module directory

## Using Environment Variables

When running applications on a cloud platform (such as Kubernetes) you often need to read config values that the platform supplies. Assume there’s an environment variable called `CLUSTER`:

```properties
my.name=Service1
my.cluster=${CLUSTER}
```

### Binding From Environment Variables

Most operating systems impose strict rules around the names that can be used for environment variables. For example, Linux shell variables can contain only letters (`a` to `z` or `A` to `Z`), numbers (`0` to `9`) or the underscore character (`_`). By convention, Unix shell variables will also have their names in UPPERCASE.

go-external-config’s relaxed binding rules are, as much as possible, designed to be compatible with these naming restrictions.

To convert a property name in the canonical-form to an environment variable name you can follow these rules:

- Replace dots (`.`) with underscores (`_`).
- Remove any dashes (`-`).
- Convert to uppercase.

For example, the configuration property `main.log-startup-info` would be an environment variable named `MAIN_LOGSTARTUPINFO`.

Environment variables can also be used when binding to object lists. To bind to a slice element, its index should be surrounded with underscores in the environment variable name.

For example, the configuration property `my.service[0].other` would use an environment variable named `MY_SERVICE_0_OTHER`.

## Property Placeholders

The values in `application.properties` and `application.yaml` are filtered through the existing `Environment` when they are used, so you can refer back to previously defined values (for example, from environment variables). The standard `${name}` property-placeholder syntax can be used anywhere within a value. Property placeholders can also specify a default value using a `:` to separate the default value from the property name, for example `${name:default}`.

The use of placeholders with and without defaults is shown in the following example:

```properties
app.name=MyApp
app.description=${app.name} is an application written by ${username:Unknown}
```

Assuming that the `username` property has not been set elsewhere, `app.description` will have the value `MyApp is an application written by Unknown`.

You can also use this technique to create “short” variants of existing properties. Some people like to use (for example) `--port=9000` instead of `--server.port=9000` to set configuration properties on the command line. You can enable this behavior by using placeholders in `application.properties`, as shown in the following example:

```properties
server.port=${port:8080}
```

## Expression Language

go-external-config provides support for [expr-lang](https://github.com/expr-lang/expr). Consider the following example:

```properties
server.threads.max=200

# keepalive threads should remain below total worker threads
server.threads.keepalive=#{${server.threads.max} / 4}
```

## Properties Preprocessing

go-external-config provides the hook point necessary to modify values contained in the Environment. You can load property from external locations, for example AWS Systems Manager Parameter Store etc. 

### Base64 Encoding

[Base64PropertySource](https://github.com/go-external-config/go/blob/main/env/Base64PropertySource.go) is useful for decoding property values in Base64 format as shown in the following example:

```properties
hidden=base64:aGlkZGVu
```

### Random Values

The [RandomValuePropertySource](https://github.com/go-external-config/go/blob/main/env/RandomValuePropertySource.go) is useful for injecting random values (for example, into secrets or test cases). It can produce int, int64, uuids, or strings, as shown in the following example:

```properties
my.secret=${random.value}
my.number=${random.int}
my.bignumber=${random.int64}
my.uuid=${random.uuid}
my.number-less-than-ten=${random.int(10)}
my.number-in-range=${random.int(1024,65536)}
```

### Cached Values

The [CachedPropertySource](https://github.com/go-external-config/go/blob/main/env/CachedPropertySource.go) is useful for caching dynamically resolved values for the lifetime of the application. Values prefixed with `cached:` are resolved only once per property key and then reused for all subsequent lookups.

This is particularly useful when combining generators such as `random.*` with values that should remain stable during the application run, for example application instance identifiers, node identifiers, or ephemeral secrets generated at startup.

```properties
node.id=cached:${random.uuid}
```

In the example above, property is resolved only once. Every subsequent lookup of `node.id` returns the same value.

Properties without the `cached:` prefix retain their original behavior. For example:

```properties
request.id=${random.uuid}
```

produces a new UUID on every lookup, which is useful for values that are expected to be unique, such as request, message, or task identifiers.

### Available Extensions

| Extension | Description |
|-----------|-------------|
| [AWS](https://github.com/go-external-config/aws) | Resolve properties from AWS Systems Manager Parameter Store and AWS Secrets Manager. |
| [Vault](https://github.com/go-external-config/vault) | Resolve properties from HashiCorp Vault. |
| [Consul](https://github.com/go-external-config/consul) | Resolve properties from HashiCorp Consul. |
| [RSA](https://github.com/go-external-config/rsa) | Decrypt RSA-encrypted configuration properties. |

Extensions are enabled simply by importing their packages.

For example, to enable AWS Parameter Store and Secrets Manager support:

```go
import _ "github.com/go-external-config/aws"
```

The extension automatically registers its property sources during Go package initialization. No explicit registration code is required.

Once registered, extensions participate in the standard property resolution process. Refer to each extension's documentation for its configuration requirements and supported property syntax.

### Custom Preprocessors

Applications can implement custom property preprocessors to intercept property lookups and provide additional resolution logic.

Property lookups can be intercepted in two ways:

- By key - recognize specific property keys or patterns and resolve them dynamically.
- By value - recognize special values returned by existing property sources and transform or resolve them.

For example, the [AWS extension](https://github.com/go-external-config/aws) supports both:

- `aws-param.my/parameter` - resolves a property directly from AWS Parameter Store.
- `aws-param:my/parameter` - resolves an AWS parameter reference stored as a property value.

Custom preprocessors implement the `env.PropertySource` interface:

```go
type PropertySource interface {
    Name() string
    HasProperty(key string) bool
    Property(key string) string
    Properties() map[string]string
}
```

Register a preprocessor using `env.RegisterPropertySource()`:

```go
env.RegisterPropertySource(NewMyPropertyPreprocessor())
```

## Working With YAML

YAML is a superset of JSON and, as such, is a convenient format for specifying hierarchical configuration data. The go-external-config automatically supports YAML as an alternative to properties.

YAML documents need to be converted from their hierarchical format to a flat structure that can be used with the `Environment`. For example, consider the following YAML document:

```yaml
environments:
  dev:
    url: "https://dev.example.com"
    name: "Developer Setup"
  prod:
    url: "https://another.example.com"
    name: "My Cool App"
```

In order to access these properties from the `Environment`, they would be flattened as follows:

```properties
environments.dev.url=https://dev.example.com
environments.dev.name=Developer Setup
environments.prod.url=https://another.example.com
environments.prod.name=My Cool App
```

Likewise, YAML lists also need to be flattened. They are represented as property keys with [index] dereferencers. For example, consider the following YAML:

```yaml
my:
  servers:
    - "dev.example.com"
    - "another.example.com"
```

The preceding example would be transformed into these properties:

```properties
my.servers[0]=dev.example.com
my.servers[1]=another.example.com
```

An empty YAML list is represented as a property with the value `[]`:

```yaml
my:
  servers: []
```

```properties
my.servers=[]
```

This allows an explicitly empty list to override a list defined in a lower-priority property source.

## Configuration Properties

Using `env.Value[string]("${property}")` to inject configuration properties can become cumbersome when working with multiple properties or hierarchical configuration. `go-external-config` provides an alternative approach that binds configuration properties directly to strongly typed Go structs.

For example:

```go
var db struct {
  Host string
  Port int
  User string
  Pass string
}

env.ConfigurationProperties(&db, "db")
```

Property values are automatically converted to the corresponding Go field types during binding. In this example, `Port` is converted to an `int`, while the remaining fields are populated as strings. The same automatic type conversion applies when resolving individual properties using `env.Value[T]()`. 

A single call to `env.ConfigurationProperties(target, prefixes...)` can apply multiple configuration prefixes. Prefixes are processed in the specified order, with later prefixes overriding earlier ones.

Both exported and unexported struct fields are supported. For exported fields, the original field name is tried first, followed by its decapitalized form. For example, the `Host` field is bound using `db.Host` or `db.host`, in that order.

Configuration properties are bound recursively, including nested structs, pointers to structs, interface fields containing pointers to structs, maps with string keys, and slices.

Interface fields are traversed recursively when they contain a non-nil pointer to a struct. Binding is performed against the concrete struct without replacing the existing object. Nil interfaces, interfaces containing typed nil pointers, and interfaces containing other types of values are not traversed recursively. The concrete implementation must be provided by the application.

Recursive binding is driven by the configuration hierarchy rather than by the structure of the target object. Nested structs are traversed only when corresponding hierarchical properties exist.

Existing values are preserved when no corresponding configuration properties are defined. During hierarchical binding, existing pointers to structs retain their identity, while nil pointers to structs are initialized only when at least one corresponding property is successfully bound.

Property placeholders (`${...}`) and expressions (`#{...}`) are resolved before property values are converted to their target types.

Values of type `time.Duration` support Go duration strings such as `100ms`, `5s`, `5m`, and `1h30m`.

Example of initializing `http.Client` and `redis.Client` with shared default properties and overrides for the specific `component`:

```go
var httpClient *http.Client = env.ConfigurationProperties(&http.Client{Transport: &http.Transport{}}, "httpClient", "component.httpClient")
var redisClient *redis.Client = redis.NewClient(env.ConfigurationProperties(&redis.Options{}, "redis", "component.redis"))
```

```yaml
httpClient:
  timeout: 30s
  transport:
    maxIdleConns: 100
    maxIdleConnsPerHost: 10
    idleConnTimeout: 90s

redis:
  addr: ${REDIS_HOST}:6379
  password: ${REDIS_PASSWORD}
  poolSize: 5
  minIdleConns: 1
  connMaxIdleTime: 5m
  dialTimeout: 5s
  readTimeout: 3s
  writeTimeout: 3s

component:
  httpClient:
    timeout: 120s
    transport:
      maxIdleConnsPerHost: 50
  redis:
    poolSize: 50
    readTimeout: 10s
    writeTimeout: 30s
  ...
```

The resulting clients inherit the shared configuration, with component-specific properties taking precedence.

Although `http.Client.Transport` is declared as the `http.RoundTripper` interface, configuration properties are bound directly to the existing `http.Transport` instance. The `component.httpClient.transport.maxIdleConnsPerHost` property overrides the shared value, while `maxIdleConns` and `idleConnTimeout` retain their original values.

Similarly, `component.redis.poolSize` overrides `redis.poolSize`, while `redis.minIdleConns` retains its original value.

### Binding Collections

Configuration properties can be bound to maps with string keys and slices. Collection elements can be scalar values, structs, or pointers to structs.

For example, consider the following configuration:

```yaml
app:
  network:
    timeout: 5s
    servers:
      primary:
        host: localhost
        port: 8080
      backup:
        host: remotehost
        port: 9090
  profiles:
    - prod
    - live
```

The configuration can be bound to the following Go structs:

```go
type Server struct {
  host string
  port int
}

type Network struct {
  timeout time.Duration
  servers map[string]*Server
}

var config struct {
  network  *Network
  profiles []string
}

env.ConfigurationProperties(&config, "app")
```

#### Merging and Overriding Collections

Maps and slices follow different overriding rules:

- Hierarchically defined maps are merged across property sources and with existing map entries. Higher-priority properties override individual map entries or fields within map elements. Entries and fields without corresponding configuration properties retain their existing values.
- Slices are replaced entirely by the highest-priority property source defining the slice. Elements and their fields are not merged with lower-priority sources.
- An explicitly empty slice (`[]`) overrides previously defined slice values.
- Existing collection values are preserved when no corresponding configuration properties are defined.
- Slice indices must be contiguous and start at zero.

These rules also apply to collections within nested structs.

#### Hierarchical Property Discovery

Hierarchical binding relies on property sources that expose their property keys through `PropertySource.Properties()`.

Non-enumerable property sources can still provide individual property values. However, they cannot independently establish a configuration hierarchy or discover map keys and slice indices.

Hierarchical binding is supported by `env.ConfigurationProperties()`. The `env.Value[T]()` and `env.BindProperties()` functions resolve individual properties and expressions without assembling hierarchical collections.

### Configuration Properties Validation

Both `env.ConfigurationProperties()` and `env.BindProperties()` support declarative validation using the `validate` field tag. Validation is performed after all configuration prefixes have been applied or all `value`-tagged fields have been populated. Validation fails on the first violated constraint.

```go
type ConnectionConfig struct {
  timeout        time.Duration `validate:"min=100ms,max=30s"`
  maxConnections int           `validate:"positive"`
}

type ServerConfig struct {
  host       string           `validate:"notBlank"`
  port       int              `validate:"min=1024,max=65535"`
  protocol   string           `validate:"#{$ in ['tcp', 'udp']}"`
  connection ConnectionConfig `validate:""`
}

server := env.ConfigurationProperties(&ServerConfig{
  connection: ConnectionConfig{timeout: 5 * time.Second, maxConnections: 100},
}, "server", "component.server")
```

```yaml
server:
  host: localhost
  port: 8080
  protocol: tcp

component:
  server:
    port: 9090
```

Validation is performed after all configuration prefixes have been applied and fails on the first violated constraint.

Validation covers the root object and nested objects traversed during binding. A field marked with `validate` also enables recursive validation of its existing contents, even when no corresponding configuration properties are defined. An empty tag (`validate:""`) enables nested validation without applying constraints to the field itself.

Supported constraints:

| Constraint | Description |
| --- | --- |
| `notNil` | Non-nil value |
| `notEmpty` | Non-empty string, array, slice, or map |
| `notBlank` | String containing non-whitespace characters |
| `min=value`, `max=value` | Inclusive numeric or duration bounds, or length bounds for strings, arrays, slices, and maps. String length is measured in Unicode code points. |
| `positive`, `positiveOrZero`, `negative`, `negativeOrZero` | Numeric sign constraints |
| `regex=pattern` | String matching a regular expression |
| `#{expression}` | Boolean expression, where `$` is the field value |

Built-in constraints other than `notNil` skip nil pointers and interfaces. Multiple constraints are separated by commas. Quote arguments containing commas with single quotes, for example `regex='^[a-z]{2,10}$'`. Expression constraints use the same expression language, property placeholders, and context variables as configuration properties.

## Profiles

go-external-config provides a way to segregate parts of your application configuration and make it be available only in certain environments. Any `Bean` can be created with `Profile` to limit when it is loaded, as shown in the following example ([go-beans](https://github.com/go-beans/go) dependency required):

```go
ioc.Bean[NotificationSender]().Profile("kafka").Factory(NewKafkaNotificationSender).Register()
ioc.Bean[NotificationSender]().Profile("rabbitmq").Factory(NewRabbitMqNotificationSender).Register()
```

You can use a `profiles.active` `Environment` property to specify which profiles are active. You can specify the property in any of the ways described earlier in this chapter. For example, you could include it in your `application.properties`, as shown in the following example:

```properties
profiles.active=dev,hsqldb
```

The first `profiles.active` value found in configuration files is used. It can be overridden by the `PROFILES_ACTIVE` environment variable, the `--profiles.active` command-line argument, or profiles set programmatically with `env.SetActiveProfiles`.

Additional profiles can be activated using the `profiles.include` property:

```properties
profiles.include=kubernetes
```

Unlike `profiles.active`, `profiles.include` values from configuration files are cumulative. Included profiles are added after the active profiles and follow the same last-wins ordering used for profile-specific configuration files.

For example:

```properties
profiles.active=prod
profiles.include=kubernetes
```

loads profile-specific configuration in the following order:

```text
application-prod.properties
application-kubernetes.properties
```

Values from `application-kubernetes.properties` can therefore override values from `application-prod.properties`.

Profiles can also be included from profile-specific configuration. For example:

```yaml
# application-prod.yaml
profiles:
  include: kubernetes
```

Activating the `prod` profile also activates the `kubernetes` profile and loads `application-kubernetes.yaml`.

Includes are resolved transitively. If `application-kubernetes.yaml` includes another profile, its profile-specific configuration is loaded as well. Duplicate and empty profile names are ignored.


### Programmatically Setting Profiles

You can programmatically set active profiles by calling `env.SetActiveProfiles("...")` before your application runs. This can be useful for tests to mock `Bean`s or other scenarios.

## Credits

[Spring Externalized Configuration](https://docs.spring.io/spring-boot/reference/features/external-config.html)

## Installation

```bash
go get github.com/go-external-config/go
```

## See also

[github.com/go-beans/go](https://github.com/go-beans/go)
