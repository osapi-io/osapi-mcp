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

package server_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type VMExecPublicTestSuite struct {
	serverSuite
}

func TestVMExecPublicTestSuite(t *testing.T) {
	suite.Run(t, new(VMExecPublicTestSuite))
}

func (s *VMExecPublicTestSuite) TestVMExec() {
	const script = "curl -H token:s3cret http://192.0.2.1"

	tests := []struct {
		name    string
		result  lab.ExecResult
		err     error
		outcome string
	}{
		{
			name:    "the audit names the record, and has neither the command nor its output",
			result:  lab.ExecResult{Record: "vm_exec-1", ExitCode: 7, Output: "s3cret"},
			outcome: audit.OutcomeOK,
		},
		{
			name:    "a command that failed to start names its record too",
			result:  lab.ExecResult{Record: "vm_exec-1"},
			err:     errors.New("run ssh: context deadline exceeded"),
			outcome: audit.OutcomeError,
		},
		{
			name:    "a command that the lab refuses has no record",
			err:     errors.New("the command is empty"),
			outcome: audit.OutcomeError,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.lab.EXPECT().Exec(gomock.Any(), alice, "ubuntu-1", script).Return(tt.result, tt.err)

			res, out := s.call("vm_exec", map[string]any{"vm": "ubuntu-1", "command": script})

			errText := ""
			if tt.err != nil {
				errText = tt.err.Error()
				s.True(res.IsError)
				s.Equal(errText, text(res))
			} else {
				s.JSONEq(s.jsonOf(tt.result), out)
			}
			begun := line("vm_exec", `{"vm":"ubuntu-1"}`, audit.OutcomeStarted, "")
			begun.Withheld = []string{"command"}
			end := line("vm_exec", `{"vm":"ubuntu-1"}`, tt.outcome, errText)
			end.Withheld, end.Record = []string{"command"}, tt.result.Record
			s.Equal([]audit.Entry{begun, end}, s.audit.entries())
			s.NotContains(s.audit.text(), "s3cret")
		})
	}
}
