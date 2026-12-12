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
	"cmp"
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type LabSessionPublicTestSuite struct {
	serverSuite
}

func TestLabSessionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(LabSessionPublicTestSuite))
}

func (s *LabSessionPublicTestSuite) TestLabSession() {
	held := lab.Lock{Held: true, Session: "osapi-1139", Machine: "laptop"}

	tests := []struct {
		name    string
		action  string
		expect  func()
		want    lab.Lock
		wantErr string
		// wantLine is the error in the audit line, when it is not wantErr.
		wantLine string
	}{
		{
			name:   "take the lab",
			action: "take",
			expect: func() {
				s.lab.EXPECT().TakeSession(gomock.Any(), "osapi-1139").Return(held, nil)
			},
			want: held,
		},
		{
			name:   "give back the lab",
			action: "give_back",
			expect: func() {
				s.lab.EXPECT().GiveBackSession(gomock.Any(), "osapi-1139").Return(lab.Lock{}, nil)
			},
		},
		{
			name:   "a lab that a different session holds",
			action: "take",
			expect: func() {
				s.lab.EXPECT().
					TakeSession(gomock.Any(), "osapi-1139").
					Return(lab.Lock{}, errors.New(`the lab is held by "session laptop osapi-7"`))
			},
			wantErr: `the lab is held by "session laptop osapi-7"`,
		},
		{
			name:   "a recipe that fails gives its output to the caller, and not to the audit",
			action: "take",
			expect: func() {
				s.lab.EXPECT().
					TakeSession(gomock.Any(), "osapi-1139").
					Return(lab.Lock{}, &lab.RecipeError{
						Err: errors.New("take the lab: mise exited 2"), Output: "the output",
					})
			},
			wantErr:  "take the lab: mise exited 2\nthe output",
			wantLine: "take the lab: mise exited 2",
		},
		{
			name:    "an action that the tool does not have",
			action:  "break",
			expect:  func() {},
			wantErr: `"break" is not an action: use take or give_back`,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.expect()

			res, out := s.call(
				"lab_session",
				map[string]any{"action": tt.action, "name": "osapi-1139"},
			)

			outcome := audit.OutcomeOK
			if tt.wantErr != "" {
				outcome = audit.OutcomeError
				s.True(res.IsError)
				s.Equal(tt.wantErr, text(res))
			} else {
				s.False(res.IsError)
				s.JSONEq(s.jsonOf(tt.want), out)
			}
			input := `{"action":"` + tt.action + `","name":"osapi-1139"}`
			s.Equal([]audit.Entry{
				line("lab_session", input, audit.OutcomeStarted, ""),
				line("lab_session", input, outcome, cmp.Or(tt.wantLine, tt.wantErr)),
			}, s.audit.entries())
		})
	}
}
