// Copyright (c) 2026 John Dewey

// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:

// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.

// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

// EnvPrefix is the prefix of each environment variable of the config:
// OSAPI_MCP_SERVER_PORT sets server.port.
const EnvPrefix = "OSAPI_MCP"

// Config is the config of serve.
type Config struct {
	// Debug logs at debug level.
	Debug     bool            `mapstructure:"debug"`
	Lab       LabConfig       `mapstructure:"lab"`
	Server    ServerConfig    `mapstructure:"server"`
	GitHub    GitHubConfig    `mapstructure:"github"`
	Audit     FileConfig      `mapstructure:"audit"`
	Feedback  FileConfig      `mapstructure:"feedback"`
	Telemetry TelemetryConfig `mapstructure:"telemetry"`
	Callers   CallersConfig   `mapstructure:"callers"`
}

// CallersConfig is what the callers of the tailnet may do. Only the config
// file has these keys: a list of callers is not one value.
type CallersConfig struct {
	// Acting are the callers that may use a tool that changes the lab. With
	// none, only a process of this machine may use one.
	Acting []caller.Rule `mapstructure:"acting"`
	// Owners are the callers that may approve a request, such as a teardown.
	// With none, nobody can make a request. A process of this machine may never
	// approve one.
	Owners []caller.Rule `mapstructure:"owners"`
}

// TelemetryConfig is what the server tells about itself.
type TelemetryConfig struct {
	// Tracing is where the spans go.
	Tracing tracing.Config `mapstructure:"tracing"`
}

// LabConfig is where the lab is.
type LabConfig struct {
	// Dir is the checkout of osapi-lab, with its .lab.
	Dir string `mapstructure:"dir"`
	// HubState is the state directory of the lab on the hub, from the home
	// directory.
	HubState string `mapstructure:"hub_state"`
}

// ServerConfig is where the server listens.
type ServerConfig struct {
	// Port is the port on loopback and on each tailnet address.
	Port int `mapstructure:"port"`
}

// GitHubConfig is what pr_status reads.
type GitHubConfig struct {
	// Owner is the owner of the repositories.
	Owner string `mapstructure:"owner"`
}

// FileConfig is a file of the server.
type FileConfig struct {
	// Path is the file, from Lab.Dir when it is not absolute.
	Path string `mapstructure:"path"`
}

// setting is one key of the config, with its flag and its default.
type setting struct {
	key   string
	flag  string
	value any
	usage string
}

// settings are each key of the config. A flag of serve sets a key first,
// then its environment variable, then the config file, then the default.
var settings = []setting{
	{"lab.dir", "lab-dir", ".", "the checkout of osapi-lab, with its .lab"},
	{
		"lab.hub_state",
		"hub-state",
		".osapi-lab",
		"the state directory of the lab on the hub, from the home directory",
	},
	{
		"server.port",
		"port",
		8765,
		"the port on loopback and on each tailnet address of this machine",
	},
	{
		"github.owner",
		"github-owner",
		"osapi-io",
		"the owner of the repositories that pr_status reads",
	},
	{"audit.path", "audit", ".lab/mcp/audit.log", "the audit log, from the checkout"},
	{
		"feedback.path",
		"feedback",
		".lab/mcp/feedback.log",
		"the notes of the feedback tool, from the checkout",
	},
	{
		"telemetry.tracing.otlp_endpoint",
		"otlp-endpoint",
		"",
		"the OTLP gRPC endpoint that gets the spans, such as localhost:4317; empty sends none",
	},
	{
		"telemetry.tracing.tls.enabled",
		"otlp-tls",
		false,
		"connect to the OTLP endpoint with TLS",
	},
}

// addFlags adds a flag for each setting of serve. The root command has the
// flags --debug and --config.
func addFlags(
	flags *pflag.FlagSet,
) {
	for _, s := range settings {
		switch v := s.value.(type) {
		case int:
			flags.Int(s.flag, v, s.usage)
		case bool:
			flags.Bool(s.flag, v, s.usage)
		default:
			flags.String(s.flag, fmt.Sprint(v), s.usage)
		}
	}
}

// loadConfig reads the config from the flags, the environment, the file
// that --config names, and the defaults. flags has the flags of serve and
// the persistent flags of the root command.
func loadConfig(
	flags *pflag.FlagSet,
) (Config, error) {
	v := viper.New()
	v.SetEnvPrefix(EnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	for _, s := range settings {
		v.SetDefault(s.key, s.value)
		if err := v.BindPFlag(s.key, flags.Lookup(s.flag)); err != nil {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	}
	if err := v.BindPFlag("debug", flags.Lookup("debug")); err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	if file := flags.Lookup("config").Value.String(); file != "" {
		v.SetConfigFile(file)
		if err := v.ReadInConfig(); err != nil {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	}

	var c Config
	// An unknown key is an error, so a wrong name of a key does not pass.
	if err := v.UnmarshalExact(&c); err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return Config{}, fmt.Errorf("server.port %d is not from 1 to 65535", c.Server.Port)
	}
	for _, list := range []struct {
		key   string
		rules []caller.Rule
	}{{"acting", c.Callers.Acting}, {"owners", c.Callers.Owners}} {
		for i, rule := range list.rules {
			if err := rule.Validate(); err != nil {
				return Config{}, fmt.Errorf("callers.%s[%d]: %w", list.key, i, err)
			}
		}
	}

	return c, nil
}
