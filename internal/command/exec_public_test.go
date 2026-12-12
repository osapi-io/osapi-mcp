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

package command_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

type ExecPublicTestSuite struct {
	suite.Suite
}

func TestExecPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExecPublicTestSuite))
}

func (s *ExecPublicTestSuite) TestRun() {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	limited, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	defer command.SetWaitDelay(200 * time.Millisecond)()

	// The attributes of a span: the program, its exit code, and the type of
	// the error.
	sh := attribute.String("process.executable.name", "sh")
	exit := func(code int) attribute.KeyValue { return attribute.Int("process.exit.code", code) }
	failed := attribute.String("error.type", "*command.ExitError")
	notStarted := attribute.String("error.type", "*errors.joinError")

	tests := []struct {
		name       string
		ctx        context.Context
		cmd        command.Command
		wantStdout string
		wantCode   int
		wantErr    string
		wantExit   bool
		// outside runs the command with no trace, so it has no span.
		outside bool
		// wantSpan are the attributes of the span of the command.
		wantSpan []attribute.KeyValue
		// wantOutput is what Output gets, when it is set.
		wantOutput string
	}{
		{
			name:       "the output of a program that succeeds",
			ctx:        context.Background(),
			cmd:        command.Command{Name: "sh", Args: []string{"-c", "echo out; echo err >&2"}},
			wantStdout: "out\n",
			wantSpan:   []attribute.KeyValue{sh, exit(0)},
		},
		{
			name:       "a command outside a trace has no span",
			ctx:        context.Background(),
			cmd:        command.Command{Name: "sh", Args: []string{"-c", "echo out"}},
			wantStdout: "out\n",
			outside:    true,
		},
		{
			name: "no part of a command is in its span, and neither is its output",
			ctx:  context.Background(),
			cmd: command.Command{
				Name:  "/bin/sh",
				Args:  []string{"-c", "cat; echo s3cret $LAB_TEST; echo s3cret >&2; exit 3"},
				Env:   []string{"LAB_TEST=s3cret"},
				Stdin: []byte("s3cret\n"),
			},
			wantStdout: "s3cret\ns3cret s3cret\n",
			wantCode:   3,
			wantErr:    "sh exited 3: s3cret",
			wantExit:   true,
			wantSpan:   []attribute.KeyValue{sh, exit(3), failed},
		},
		{
			name: "stdin, env and the working directory reach the program",
			ctx:  context.Background(),
			cmd: command.Command{
				Name:  "sh",
				Args:  []string{"-c", `read line; echo "$line $LAB_TEST $(pwd)"`},
				Env:   []string{"LAB_TEST=set"},
				Dir:   "/",
				Stdin: []byte("in\n"),
			},
			wantStdout: "in set /\n",
			wantSpan:   []attribute.KeyValue{sh, exit(0)},
		},
		{
			name: "an exit code that is not zero, with stderr",
			ctx:  context.Background(),
			cmd: command.Command{
				Name: "sh",
				Args: []string{"-c", "echo partial; echo bad >&2; exit 3"},
			},
			wantStdout: "partial\n",
			wantCode:   3,
			wantErr:    "sh exited 3: bad",
			wantExit:   true,
			wantSpan:   []attribute.KeyValue{sh, exit(3), failed},
		},
		{
			name:     "an exit code that is not zero, with no stderr",
			ctx:      context.Background(),
			cmd:      command.Command{Name: "sh", Args: []string{"-c", "exit 2"}},
			wantCode: 2,
			wantErr:  "sh exited 2",
			wantExit: true,
			wantSpan: []attribute.KeyValue{sh, exit(2), failed},
		},
		{
			name: "a long stderr keeps its end",
			ctx:  context.Background(),
			cmd: command.Command{
				Name: "sh",
				Args: []string{
					"-c",
					"head -c 3000 /dev/zero | tr '\\0' a >&2; echo END >&2; exit 1",
				},
			},
			wantCode: 1,
			wantErr:  "sh exited 1: " + strings.Repeat("a", 2045) + "END",
			wantExit: true,
			wantSpan: []attribute.KeyValue{sh, exit(1), failed},
		},
		{
			name: "Output gets stdout and stderr, and the error has none",
			ctx:  context.Background(),
			cmd: command.Command{
				Name: "sh",
				Args: []string{"-c", "echo out; echo bad >&2; exit 4"},
			},
			wantCode:   4,
			wantErr:    "sh exited 4",
			wantExit:   true,
			wantOutput: "out\nbad\n",
			wantSpan:   []attribute.KeyValue{sh, exit(4), failed},
		},
		{
			name: "a process that keeps the output of a program that succeeded does not hold the call",
			ctx:  context.Background(),
			cmd: command.Command{
				Name: "sh", Args: []string{"-c", "echo out; sleep 20 &"},
			},
			wantStdout: "out\n",
			wantSpan:   []attribute.KeyValue{sh, exit(0)},
		},
		{
			name: "a process that keeps the output of a program that the limit stopped does not hold the call",
			ctx:  limited,
			cmd: command.Command{
				Name: "sh", Args: []string{"-c", "echo out; sleep 20 & sleep 20"},
			},
			wantStdout: "out\n",
			wantErr:    "context deadline exceeded",
			wantSpan:   []attribute.KeyValue{sh, exit(-1), notStarted},
		},
		{
			name:    "a program that is not on PATH",
			ctx:     context.Background(),
			cmd:     command.Command{Name: "lab-no-such-program"},
			wantErr: "run lab-no-such-program:",
			wantSpan: []attribute.KeyValue{
				attribute.String("process.executable.name", "lab-no-such-program"), notStarted,
			},
		},
		{
			name:     "a canceled context",
			ctx:      canceled,
			cmd:      command.Command{Name: "sh", Args: []string{"-c", "sleep 5"}},
			wantErr:  "context canceled",
			wantSpan: []attribute.KeyValue{sh, notStarted},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			spans := tracetest.NewSpanRecorder()
			previous := otel.GetTracerProvider()
			otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
			defer otel.SetTracerProvider(previous)
			ctx := tt.ctx
			if !tt.outside {
				ctx, _ = tracing.Root(ctx, "tool.denials")
			}

			var output bytes.Buffer
			if tt.wantOutput != "" {
				tt.cmd.Output = &output
			}

			start := time.Now()
			res, err := command.Exec{}.Run(ctx, tt.cmd)
			s.Less(time.Since(start), 10*time.Second)

			s.Equal(tt.wantOutput, output.String())
			if tt.outside {
				s.Empty(spans.Ended())
			} else {
				s.Require().Len(spans.Ended(), 1)
				span := spans.Ended()[0]
				s.Equal("exec "+filepath.Base(tt.cmd.Name), span.Name())
				s.Equal(tt.wantSpan, span.Attributes())
				s.Equal(tt.wantErr != "", span.Status().Code == codes.Error)
				s.NotContains(
					fmt.Sprintf("%+v", tracetest.SpanStubFromReadOnlySpan(span)),
					"s3cret",
				)
			}
			s.Equal(tt.wantStdout, string(res.Stdout))
			s.Equal(tt.wantCode, res.ExitCode)
			if tt.wantErr == "" {
				s.NoError(err)

				return
			}
			s.ErrorContains(err, tt.wantErr)
			var exitErr *command.ExitError
			s.Equal(tt.wantExit, errors.As(err, &exitErr))
		})
	}
}
