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

type TeardownPublicTestSuite struct {
	serverSuite
}

func TestTeardownPublicTestSuite(t *testing.T) {
	suite.Run(t, new(TeardownPublicTestSuite))
}

func (s *TeardownPublicTestSuite) TestTeardown() {
	const input = `{"session":"osapi-1139"}`
	request := lab.Run{
		ID:      "teardown-1",
		Kind:    "teardown",
		Session: "osapi-1139",
		Status:  "requested",
		Started: now,
	}

	tests := []struct {
		name    string
		expect  func()
		wantErr string
	}{
		{
			name: "the call gives the request, and starts no run",
			expect: func() {
				run := request
				run.Caller = &alice
				s.lab.EXPECT().RequestTeardown(gomock.Any(), alice, "osapi-1139").Return(run, nil)
			},
		},
		{
			name: "a request that the lab refuses is an error",
			expect: func() {
				s.lab.EXPECT().RequestTeardown(gomock.Any(), alice, "osapi-1139").
					Return(lab.Run{}, errors.New("nobody holds the lab"))
			},
			wantErr: "nobody holds the lab",
		},
		{
			name:    "a config with no owner makes no request",
			expect:  func() { s.server.Owners = nil },
			wantErr: "nobody can approve a request: callers.owners of the config of the server is empty",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.expect()

			res, out := s.call("teardown", map[string]any{"session": "osapi-1139"})

			end := line("teardown", input, audit.OutcomeOK, "")
			if tt.wantErr != "" {
				s.True(res.IsError)
				s.Equal(tt.wantErr, text(res))
				end = line("teardown", input, audit.OutcomeError, tt.wantErr)
			} else {
				s.JSONEq(s.jsonOf(request), out)
				end.Record = request.ID
			}
			s.Equal(
				[]audit.Entry{line("teardown", input, audit.OutcomeStarted, ""), end},
				s.audit.entries(),
			)
		})
	}
}
