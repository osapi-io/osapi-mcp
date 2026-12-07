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
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type IntSummaryPublicTestSuite struct {
	serverSuite
}

func TestIntSummaryPublicTestSuite(t *testing.T) {
	suite.Run(t, new(IntSummaryPublicTestSuite))
}

// lab0 is a summary of a run with no result.
func lab0() lab.IntSummary {
	return lab.IntSummary{Dir: ".lab/int", Results: []lab.IntResult{}}
}

func (s *IntSummaryPublicTestSuite) TestIntSummary() {
	summary := lab.IntSummary{Dir: ".lab/runs/int-1/int", Results: []lab.IntResult{
		{
			VM:     "fedora-1",
			Client: "cli",
			Status: "fail",
			Log:    ".lab/runs/int-1/int/fedora-1-cli.log",
			New:    []string{"TestBehaviorSuite/TestWrites/ntp_create"},
			Known: []lab.KnownFailure{
				{Test: "TestScenarioSuite", Issue: "https://github.com/osapi-io/osapi/issues/2"},
			},
		},
	}}

	tests := []struct {
		name        string
		args        map[string]any
		runID       string
		vms         []string
		clients     []string
		err         error
		want        string
		wantErr     string
		wantOutcome string
	}{
		{
			name: "a run by its ID, for the VMs and clients named",
			args: map[string]any{
				"run_id":  "int-1",
				"vms":     []string{"fedora-1"},
				"clients": []string{"cli"},
			},
			runID:       "int-1",
			vms:         []string{"fedora-1"},
			clients:     []string{"cli"},
			want:        s.jsonOf(summary),
			wantOutcome: audit.OutcomeOK,
		},
		{
			name:        "a run that does not exist is an error of the tool, in the audit",
			args:        map[string]any{"run_id": "int-2"},
			runID:       "int-2",
			err:         errors.New(`no run "int-2": file does not exist`),
			wantErr:     `no run "int-2": file does not exist`,
			wantOutcome: audit.OutcomeError,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.lab.EXPECT().IntSummary(tt.runID, tt.vms, tt.clients).Return(summary, tt.err)

			res, out := s.call("int_summary", tt.args)

			if tt.wantErr != "" {
				s.True(res.IsError)
				s.Equal(tt.wantErr, text(res))
			} else {
				s.False(res.IsError)
				s.JSONEq(tt.want, out)
			}
			input, err := json.Marshal(tt.args)
			s.Require().NoError(err)
			s.Equal([]audit.Entry{{
				Time: now, Caller: alice, Tool: "int_summary", Input: input,
				Outcome: tt.wantOutcome, Error: tt.wantErr, Duration: "0s",
			}}, s.audit.entries())
		})
	}
}
