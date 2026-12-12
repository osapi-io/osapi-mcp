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
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/cmd"
	"github.com/osapi-io/osapi-mcp/internal/cli"
)

type RootPublicTestSuite struct {
	suite.Suite
}

func TestRootPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RootPublicTestSuite))
}

// failWriter fails each write, as a closed pipe does.
type failWriter struct{}

func (failWriter) Write(
	[]byte,
) (int, error) {
	return 0, errors.New("broken pipe")
}

// syncBuffer is a bytes.Buffer that the goroutines of the server can
// write to while a test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(
	p []byte,
) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// executeCase is one run of the osapi-mcp command, a row of the test of a
// function that the command reaches.
type executeCase struct {
	name string
	ctx  context.Context
	args []string
	out  io.Writer
	// setup, when set, runs before the command and returns its restore.
	setup        func() func()
	validateFunc func(code int, out, errOut string)
}

// runExecute runs each case through cmd.Execute.
func runExecute(
	s *suite.Suite,
	tests []executeCase,
) {
	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.setup != nil {
				defer tt.setup()()
			}
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			var out, errOut syncBuffer
			var w io.Writer = &out
			if tt.out != nil {
				w = tt.out
			}
			code := cmd.Execute(ctx, tt.args, strings.NewReader(""), w, &errOut)
			tt.validateFunc(code, out.String(), errOut.String())
		})
	}
}

func (s *RootPublicTestSuite) TestExecute() {
	tests := []executeCase{
		{
			name: "no command prints the help",
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "Serve typed tools of the osapi lab over MCP")
				s.Contains(out, "serve")
				s.Contains(out, "version")
			},
		},
		{
			name: "a command that does not exist fails",
			args: []string{"teardown"},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Equal(
					"error: unknown command \"teardown\" for \"osapi-mcp\"\n"+
						"Run 'osapi-mcp --help' for usage.\n",
					errOut,
				)
			},
		},
		{
			name: "the help of the root has the banner",
			args: []string{"--help"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, cli.Banner(&bytes.Buffer{}))
			},
		},
		{
			name: "the help of serve has no banner",
			args: []string{"serve", "--help"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.NotContains(out, cli.Banner(&bytes.Buffer{}))
				s.Contains(out, "--lab-dir")
				s.Contains(out, "--debug")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *RootPublicTestSuite) TestNewLogger() {
	tests := []struct {
		name      string
		debug     bool
		wantDebug bool
	}{
		{name: "info level by default", debug: false, wantDebug: false},
		{name: "debug level with --debug", debug: true, wantDebug: true},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var buf bytes.Buffer
			logger := cmd.NewLogger(&buf, tt.debug)
			logger.Debug("a debug line")
			logger.Info("an info line")

			s.Contains(buf.String(), "an info line")
			s.Equal(tt.wantDebug, strings.Contains(buf.String(), "a debug line"))
		})
	}
}
