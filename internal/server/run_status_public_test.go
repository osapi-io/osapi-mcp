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
	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type RunStatusPublicTestSuite struct {
	serverSuite
}

func TestRunStatusPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RunStatusPublicTestSuite))
}

func (s *RunStatusPublicTestSuite) TestRunStatus() {
	// record is the record of a command with a secret, which by sent.
	record := func(by *caller.Caller) lab.Run {
		return lab.Run{
			ID:       "bump-1",
			Kind:     "vm_exec",
			Targets:  []string{"ubuntu-1"},
			Status:   "ok",
			Started:  now,
			Ended:    &now,
			ExitCode: new(0),
			Command:  "curl -H token:s3cret",
			Caller:   by,
		}
	}
	withheld := record(nil)
	withheld.Command = ""
	own := record(nil)
	request := lab.Run{
		ID: "bump-1", Kind: "teardown", Session: "osapi-1139", Caller: &alice,
		Status: "requested", Started: now,
	}
	unnamed := request
	unnamed.Caller = nil

	tests := []struct {
		name string
		// who is the caller, when it is not alice.
		who caller.Caller
		run lab.Run
		err error
		// want is the run that the caller gets, when it is not run.
		want *lab.Run
	}{
		{
			name: "a run that failed, with the end of its output",
			run: lab.Run{
				ID: "bump-1", Kind: "bump", Session: "osapi-1139", Status: "failed",
				Started: now, Ended: &now, Error: "mise exited 2", Tail: "UNREACHABLE",
			},
		},
		{
			name: "a command, for the caller that sent it in a different connection",
			run: record(&caller.Caller{
				LocalUser: "alice", PID: 4242, Command: "claude", Addr: "127.0.0.1:2",
			}),
			want: &own,
		},
		{
			name: "a command of a different process has its state and no text",
			run: record(&caller.Caller{
				LocalUser: "alice", PID: 4243, Command: "claude", Addr: "127.0.0.1:1",
			}),
			want: &withheld,
		},
		{
			name: "a command of a peer of the tailnet has its state and no text",
			run:  record(&peer),
			want: &withheld,
		},
		{
			name: "a command whose record names no caller has no text",
			run:  record(nil),
			want: &withheld,
		},
		{
			name: "a request, for an owner, with the caller that made it",
			who:  owner,
			run:  request,
		},
		{
			name: "a request, for a caller that is not an owner, with no caller",
			who:  alice,
			run:  request,
			want: &unnamed,
		},
		{
			name: "a command, for an owner, has no text: nobody asked for its approval",
			who:  owner,
			run:  record(&alice),
			want: &withheld,
		},
		{
			name: "a run that does not exist",
			err:  errors.New(`no run "bump-1"`),
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.who.Node != "" {
				s.who = tt.who
			}
			s.lab.EXPECT().Run(gomock.Any(), "bump-1").Return(tt.run, tt.err)

			res, out := s.call("run_status", map[string]any{"run_id": "bump-1"})

			outcome, errText := audit.OutcomeOK, ""
			if tt.err != nil {
				outcome, errText = audit.OutcomeError, tt.err.Error()
				s.True(res.IsError)
				s.Equal(errText, text(res))
			} else {
				want := tt.run
				if tt.want != nil {
					want = *tt.want
				}
				s.JSONEq(s.jsonOf(want), out)
			}
			want := line("run_status", `{"run_id":"bump-1"}`, outcome, errText)
			want.Caller = s.who
			s.Equal([]audit.Entry{want}, s.audit.entries())
		})
	}
}
