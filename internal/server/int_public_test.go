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
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type IntPublicTestSuite struct {
	serverSuite
}

func TestIntPublicTestSuite(t *testing.T) {
	suite.Run(t, new(IntPublicTestSuite))
}

func (s *IntPublicTestSuite) TestInt() {
	const input = `{"clients":["cli"],"osapi":"/src/osapi-1139","session":"osapi-1139","vms":["ubuntu-1"]}`
	run := lab.Run{ID: "int-1", Kind: "int", Session: "osapi-1139", Status: "running", Started: now}
	// begun is the audit line of the call that started the run, and end
	// returns the line of the end of the run. The two name the run.
	begun := line("int", input, audit.OutcomeOK, "")
	begun.Record = run.ID
	end := func(outcome string, errText string) audit.Entry {
		e := line("int", input, outcome, errText)
		e.Record, e.Duration = run.ID, "2m0s"

		return e
	}

	tests := []struct {
		name string
		err  error
		// runErr is the error of the run when it ends.
		runErr string
		// failEnd is an audit log that fails when the run ends.
		failEnd bool
		want    []audit.Entry
		wantLog string
	}{
		{
			name: "the call gives the run, and the end of the run has its line",
			want: []audit.Entry{
				line("int", input, audit.OutcomeStarted, ""),
				begun,
				end(audit.OutcomeOK, ""),
			},
		},
		{
			name:   "a run that fails has its error in the line of its end",
			runErr: "mise exited 2",
			want: []audit.Entry{
				line("int", input, audit.OutcomeStarted, ""),
				begun,
				end(audit.OutcomeError, "mise exited 2"),
			},
		},
		{
			name:    "an end whose line cannot be written goes to the log of the server",
			failEnd: true,
			want: []audit.Entry{
				line("int", input, audit.OutcomeStarted, ""),
				begun,
			},
			wantLog: `msg="the end of a run has no audit line" run=int-1 error="write audit entry: disk full"`,
		},
		{
			name: "a run that the lab refuses",
			err:  errors.New(`the session "osapi-1139" does not hold the lab: nobody does`),
			want: []audit.Entry{
				line("int", input, audit.OutcomeStarted, ""),
				line(
					"int",
					input,
					audit.OutcomeError,
					`the session "osapi-1139" does not hold the lab: nobody does`,
				),
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var ended func(lab.Run)
			s.lab.EXPECT().
				Int(gomock.Any(), lab.RunInput{
					Session: "osapi-1139", Targets: []string{"ubuntu-1"}, Clients: []string{"cli"},
					Checkout: "/src/osapi-1139",
				}, gomock.Any()).
				DoAndReturn(func(_ context.Context, _ lab.RunInput, f func(lab.Run)) (lab.Run, error) {
					ended = f
					if tt.err != nil {
						return lab.Run{}, tt.err
					}

					return run, nil
				})

			res, out := s.call("int", map[string]any{
				"session": "osapi-1139", "vms": []string{"ubuntu-1"}, "clients": []string{"cli"},
				"osapi": "/src/osapi-1139",
			})

			if tt.err != nil {
				s.True(res.IsError)
				s.Equal(tt.err.Error(), text(res))
			} else {
				s.JSONEq(s.jsonOf(run), out)
				s.audit.setFail(tt.failEnd)
				done, at := run, now.Add(2*time.Minute)
				done.Ended, done.Error = &at, tt.runErr
				ended(done)
			}
			s.Equal(tt.want, s.audit.entries())
			if tt.wantLog != "" {
				s.Contains(s.logs.String(), tt.wantLog)
			}
		})
	}
}
