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

package cmd_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/cmd"
	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

type ConfigPublicTestSuite struct {
	suite.Suite
}

func TestConfigPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ConfigPublicTestSuite))
}

// defaults is the config with no flag, no environment and no file.
var defaults = cmd.Config{
	Lab:      cmd.LabConfig{Dir: ".", HubState: ".osapi-lab"},
	Server:   cmd.ServerConfig{Port: 8765},
	GitHub:   cmd.GitHubConfig{Owner: "osapi-io"},
	Audit:    cmd.FileConfig{Path: ".lab/mcp/audit.log"},
	Feedback: cmd.FileConfig{Path: ".lab/mcp/feedback.log"},
}

func (s *ConfigPublicTestSuite) TestLoadConfig() {
	dir := s.T().TempDir()
	file := filepath.Join(dir, "osapi-mcp.yaml")
	s.Require().NoError(os.WriteFile(file, []byte(
		"lab:\n  dir: /lab\nserver:\n  port: 9000\ngithub:\n  owner: example\n",
	), 0o600))
	bad := filepath.Join(dir, "bad.yaml")
	s.Require().NoError(os.WriteFile(bad, []byte("lab: [\n"), 0o600))

	acting := filepath.Join(dir, "acting.yaml")
	s.Require().NoError(os.WriteFile(acting, []byte("callers:\n  acting:\n"+
		"    - node: laptop\n      login: alice@example.com\n    - tags: [\"tag:ci\"]\n"+
		"  owners:\n    - node: phone\n      login: alice@example.com\n"), 0o600))
	owners := filepath.Join(dir, "owners.yaml")
	s.Require().
		NoError(os.WriteFile(owners, []byte("callers:\n  owners:\n    - node: phone\n"), 0o600))
	entry := filepath.Join(dir, "entry.yaml")
	s.Require().NoError(os.WriteFile(entry, []byte("callers:\n  acting:\n"+
		"    - node: laptop\n      login: alice@example.com\n      tag: ci\n"), 0o600))
	key := filepath.Join(dir, "key.yaml")
	s.Require().NoError(os.WriteFile(key, []byte("audit:\n  file: audit.log\n"), 0o600))
	login := filepath.Join(dir, "login.yaml")
	s.Require().NoError(os.WriteFile(login, []byte("callers:\n  acting:\n"+
		"    - tags: [\"tag:ci\"]\n    - login: alice@example.com\n"), 0o600))

	with := func(edit func(c *cmd.Config)) cmd.Config {
		c := defaults
		edit(&c)

		return c
	}

	tests := []struct {
		name string
		// flags are the flags that LoadConfig reads; nil is cmd.NewFlags.
		flags   *pflag.FlagSet
		args    []string
		env     map[string]string
		want    cmd.Config
		wantErr string
	}{
		{
			name: "the defaults",
			want: defaults,
		},
		{
			name: "the file over the defaults",
			args: []string{"--config", file},
			want: with(func(c *cmd.Config) {
				c.Lab.Dir, c.Server.Port, c.GitHub.Owner = "/lab", 9000, "example"
			}),
		},
		{
			name: "the environment over the file",
			args: []string{"-f", file},
			env: map[string]string{
				"OSAPI_MCP_SERVER_PORT":   "9001",
				"OSAPI_MCP_FEEDBACK_PATH": "/notes",
			},
			want: with(func(c *cmd.Config) {
				c.Lab.Dir, c.Server.Port, c.GitHub.Owner = "/lab", 9001, "example"
				c.Feedback.Path = "/notes"
			}),
		},
		{
			name: "a flag over the environment",
			args: []string{
				"-f",
				file,
				"--port",
				"9002",
				"--hub-state",
				"state",
				"--audit",
				"/audit",
			},
			env: map[string]string{"OSAPI_MCP_SERVER_PORT": "9001"},
			want: with(func(c *cmd.Config) {
				c.Lab.Dir, c.Server.Port, c.GitHub.Owner = "/lab", 9002, "example"
				c.Lab.HubState, c.Audit.Path = "state", "/audit"
			}),
		},
		{
			name: "the endpoint of the spans from a flag, and its TLS from the environment",
			args: []string{"--otlp-endpoint", "jaeger.example.com:4317"},
			env:  map[string]string{"OSAPI_MCP_TELEMETRY_TRACING_TLS_ENABLED": "true"},
			want: with(func(c *cmd.Config) {
				c.Telemetry.Tracing = tracing.Config{
					OTLPEndpoint: "jaeger.example.com:4317", TLS: tracing.TLSConfig{Enabled: true},
				}
			}),
		},
		{
			name:    "an unknown key in the file is an error",
			args:    []string{"-f", key},
			wantErr: "read config: decoding failed due to the following error(s):\n\n'audit' has invalid keys: file",
		},
		{
			name:    "an unknown key in a caller is an error",
			args:    []string{"-f", entry},
			wantErr: "read config: decoding failed due to the following error(s):\n\n'callers.acting[0]' has invalid keys: tag",
		},
		{
			name: "the callers that may act and that may approve, from the file",
			args: []string{"-f", acting},
			want: with(func(c *cmd.Config) {
				c.Callers.Acting = []caller.Rule{
					{Node: "laptop", Login: "alice@example.com"}, {Tags: []string{"tag:ci"}},
				}
				c.Callers.Owners = []caller.Rule{{Node: "phone", Login: "alice@example.com"}}
			}),
		},
		{
			name:    "a node alone does not name an owner",
			args:    []string{"-f", owners},
			wantErr: "callers.owners[0]: name a node and its login, or only tags",
		},
		{
			name:    "a login alone does not name a caller that may act",
			args:    []string{"-f", login},
			wantErr: "callers.acting[1]: name a node and its login, or only tags",
		},
		{
			name: "a config file that does not exist",
			args: []string{"-f", filepath.Join(dir, "none.yaml")},
			wantErr: "read config: open " + filepath.Join(
				dir,
				"none.yaml",
			) + ": no such file or directory",
		},
		{
			name:    "a config file that is not YAML",
			args:    []string{"-f", bad},
			wantErr: "read config: While parsing config: yaml: line 1: did not find expected node content",
		},
		{
			name:    "a port that is not a number",
			env:     map[string]string{"OSAPI_MCP_SERVER_PORT": "many"},
			wantErr: "read config: decoding failed due to the following error(s):\n\n'server.port' cannot parse value as 'int': strconv.ParseInt: invalid syntax",
		},
		{
			name:    "a port that is out of range",
			args:    []string{"--port", "70000"},
			wantErr: "server.port 70000 is not from 1 to 65535",
		},
		{
			name:    "flags with no flag of a setting",
			flags:   pflag.NewFlagSet("serve", pflag.ContinueOnError),
			wantErr: `read config: flag for "lab.dir" is nil`,
		},
		{
			name: "flags with no --debug",
			flags: func() *pflag.FlagSet {
				flags := pflag.NewFlagSet("serve", pflag.ContinueOnError)
				cmd.AddFlags(flags)

				return flags
			}(),
			wantErr: `read config: flag for "debug" is nil`,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			for k, v := range tt.env {
				s.T().Setenv(k, v)
			}
			flags := tt.flags
			if flags == nil {
				flags = cmd.NewFlags()
			}
			s.Require().NoError(flags.Parse(tt.args))

			got, err := cmd.LoadConfig(flags)

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
