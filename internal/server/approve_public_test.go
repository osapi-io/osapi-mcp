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
	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

// notOwner is the refusal of approve to a caller that is not an owner.
const notOwner = "only a caller of the tailnet that callers.owners of the config lists may approve a request, " +
	"and no process of the machine of the server"

type ApprovePublicTestSuite struct {
	serverSuite
}

func TestApprovePublicTestSuite(t *testing.T) {
	suite.Run(t, new(ApprovePublicTestSuite))
}

func (s *ApprovePublicTestSuite) TestApprove() {
	const input = `{"request_id":"teardown-1"}`
	run := lab.Run{
		ID: "teardown-1", Kind: "teardown", Session: "osapi-1139", Caller: &alice,
		Status: "running", Started: now,
	}

	tests := []struct {
		name string
		who  caller.Caller
		// refused is a caller that does not get to the lab, so the mock of the
		// lab expects no call.
		refused bool
		err     error
		wantErr string
	}{
		{
			name: "an owner starts the run, and the end of the run has its line",
			who:  owner,
		},
		{
			name:    "a request that the lab refuses is an error",
			who:     owner,
			err:     errors.New("the caller that made a request cannot approve it"),
			wantErr: "the caller that made a request cannot approve it",
		},
		{
			name:    "a process of the machine on loopback is not an owner",
			who:     alice,
			refused: true,
			wantErr: notOwner,
		},
		{
			name:    "a process of the machine is not an owner through a tailnet address",
			who:     caller.Caller{Login: owner.Login, Node: owner.Node, Addr: "100.64.0.1:51000"},
			refused: true,
			wantErr: notOwner,
		},
		{
			name: "a process of the machine is not an owner through that address in its IPv6 form",
			who: caller.Caller{
				Login: owner.Login, Node: owner.Node, Addr: "[::ffff:100.64.0.1]:51000",
			},
			refused: true,
			wantErr: notOwner,
		},
		{
			name:    "a caller with no address is not an owner",
			who:     caller.Caller{Login: owner.Login, Node: owner.Node},
			refused: true,
			wantErr: notOwner,
		},
		{
			name: "a caller that may act is not an owner",
			who: caller.Caller{
				Login: "alice@example.com",
				Node:  "desktop",
				Addr:  "100.64.0.3:51000",
			},
			refused: true,
			wantErr: notOwner,
		},
		{
			name:    "a different machine of the user of an owner is not an owner",
			who:     peer,
			refused: true,
			wantErr: notOwner,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.who = tt.who
			var ended func(lab.Run)
			if !tt.refused {
				s.lab.EXPECT().Approve(gomock.Any(), tt.who, "teardown-1", gomock.Any()).
					DoAndReturn(func(_ context.Context, _ caller.Caller, _ string, f func(lab.Run)) (lab.Run, error) {
						ended = f
						if tt.err != nil {
							return lab.Run{}, tt.err
						}

						return run, nil
					})
			}

			res, out := s.call("approve", map[string]any{"request_id": "teardown-1"})

			entry := func(tool string, outcome string, errText string) audit.Entry {
				e := line(tool, input, outcome, errText)
				e.Caller = tt.who

				return e
			}
			want := []audit.Entry{entry("approve", audit.OutcomeStarted, "")}
			if tt.wantErr != "" {
				s.True(res.IsError)
				s.Equal(tt.wantErr, text(res))
				if tt.refused {
					want = nil
				}
				s.Equal(
					append(want, entry("approve", audit.OutcomeError, tt.wantErr)),
					s.audit.entries(),
				)

				return
			}
			s.JSONEq(s.jsonOf(run), out)
			done, at := run, now.Add(2*time.Minute)
			done.Ended = &at
			ended(done)
			approved, end := entry(
				"approve",
				audit.OutcomeOK,
				"",
			), entry(
				"teardown",
				audit.OutcomeOK,
				"",
			)
			approved.Record, end.Record, end.Duration = run.ID, run.ID, "2m0s"
			s.Equal(append(want, approved, end), s.audit.entries())
		})
	}
}
