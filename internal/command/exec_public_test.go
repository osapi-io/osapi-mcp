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
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/internal/command"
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

	tests := []struct {
		name       string
		ctx        context.Context
		cmd        command.Command
		wantStdout string
		wantCode   int
		wantErr    string
		wantExit   bool
	}{
		{
			name:       "the output of a program that succeeds",
			ctx:        context.Background(),
			cmd:        command.Command{Name: "sh", Args: []string{"-c", "echo out; echo err >&2"}},
			wantStdout: "out\n",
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
		},
		{
			name:     "an exit code that is not zero, with no stderr",
			ctx:      context.Background(),
			cmd:      command.Command{Name: "sh", Args: []string{"-c", "exit 2"}},
			wantCode: 2,
			wantErr:  "sh exited 2",
			wantExit: true,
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
		},
		{
			name:    "a program that is not on PATH",
			ctx:     context.Background(),
			cmd:     command.Command{Name: "lab-no-such-program"},
			wantErr: "run lab-no-such-program:",
		},
		{
			name:    "a canceled context",
			ctx:     canceled,
			cmd:     command.Command{Name: "sh", Args: []string{"-c", "sleep 5"}},
			wantErr: "context canceled",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			res, err := command.Exec{}.Run(tt.ctx, tt.cmd)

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
