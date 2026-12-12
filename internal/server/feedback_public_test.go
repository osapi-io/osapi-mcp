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
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/feedback"
)

type FeedbackPublicTestSuite struct {
	serverSuite
}

func TestFeedbackPublicTestSuite(t *testing.T) {
	suite.Run(t, new(FeedbackPublicTestSuite))
}

// note is the note of each test, as the server keeps it.
var note = feedback.Entry{
	Time:     now,
	Caller:   alice,
	Workflow: "find which VM failed a test",
	Instead:  "grep of each log in .lab/int",
	Wish:     "int_summary with the failed VMs first",
	Cost:     "6 commands",
}

func (s *FeedbackPublicTestSuite) TestFeedback() {
	long := strings.Repeat("a", 2001)

	tests := []struct {
		name    string
		args    map[string]any
		add     bool
		want    feedback.Entry
		err     error
		wantErr string
		// withheld are the texts that the audit line only names.
		withheld []string
		// record is the note that the audit line names.
		record string
	}{
		{
			name: "a note with each text, and the caller that the server names",
			args: map[string]any{
				"workflow": note.Workflow,
				"instead":  note.Instead,
				"wish":     note.Wish,
				"cost":     note.Cost,
			},
			add:      true,
			want:     note,
			withheld: []string{"workflow", "instead", "wish", "cost"},
			record:   "2026-12-06T18:00:00Z",
		},
		{
			name:     "a note with only the texts that it needs",
			args:     map[string]any{"workflow": "w", "wish": "x"},
			add:      true,
			want:     feedback.Entry{Time: now, Caller: alice, Workflow: "w", Wish: "x"},
			withheld: []string{"workflow", "wish"},
			record:   "2026-12-06T18:00:00Z",
		},
		{
			name:     "a workflow that is only blank",
			args:     map[string]any{"workflow": " ", "wish": "x"},
			wantErr:  "feedback needs a workflow",
			withheld: []string{"workflow", "wish"},
		},
		{
			name:     "a wish that is only blank",
			args:     map[string]any{"workflow": "w", "wish": "\t"},
			wantErr:  "feedback needs a wish",
			withheld: []string{"workflow", "wish"},
		},
		{
			name:     "a text that is too long",
			args:     map[string]any{"workflow": "w", "wish": "x", "cost": long},
			wantErr:  "the cost of feedback has more than 2000 characters",
			withheld: []string{"workflow", "wish", "cost"},
		},
		{
			name:     "a store that cannot keep the note",
			args:     map[string]any{"workflow": "w", "wish": "x"},
			add:      true,
			want:     feedback.Entry{Time: now, Caller: alice, Workflow: "w", Wish: "x"},
			err:      errors.New("write feedback: disk full"),
			wantErr:  "write feedback: disk full",
			withheld: []string{"workflow", "wish"},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.add {
				s.feedback.EXPECT().Add(gomock.Any(), tt.want).Return(tt.err)
			}

			res, out := s.call("feedback", tt.args)

			line := audit.Entry{
				Time: now, Caller: alice, Tool: "feedback", Input: json.RawMessage(`{}`),
				Withheld: tt.withheld, Record: tt.record, Outcome: audit.OutcomeOK, Duration: "0s",
			}
			if tt.wantErr != "" {
				line.Outcome, line.Error = audit.OutcomeError, tt.wantErr
			}
			s.Equal([]audit.Entry{line}, s.audit.entries())
			if tt.wantErr != "" {
				s.True(res.IsError)
				s.Equal(tt.wantErr, text(res))

				return
			}
			s.False(res.IsError)
			s.JSONEq(s.jsonOf(map[string]any{"recorded": tt.want}), out)
		})
	}
}

func (s *FeedbackPublicTestSuite) TestFeedbackList() {
	tests := []struct {
		name      string
		args      map[string]any
		wantLimit int
		entries   []feedback.Entry
		skipped   int
		err       error
		wantErr   string
	}{
		{
			name:      "50 notes when the caller gives no limit, and the lines that are not a note",
			args:      map[string]any{},
			wantLimit: 50,
			entries:   []feedback.Entry{note},
			skipped:   2,
		},
		{
			name:      "the limit that the caller gives",
			args:      map[string]any{"limit": 500},
			wantLimit: 500,
			entries:   []feedback.Entry{},
		},
		{
			name:    "a limit that is too large",
			args:    map[string]any{"limit": 501},
			wantErr: "limit 501 is not from 1 to 500",
		},
		{
			name:    "a limit below zero",
			args:    map[string]any{"limit": -1},
			wantErr: "limit -1 is not from 1 to 500",
		},
		{
			name:      "a store that cannot be read",
			args:      map[string]any{},
			wantLimit: 50,
			err:       errors.New("read feedback: line 2: bad"),
			wantErr:   "read feedback: line 2: bad",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.wantLimit != 0 {
				s.feedback.EXPECT().
					List(gomock.Any(), tt.wantLimit).
					Return(feedback.List{Entries: tt.entries, Skipped: tt.skipped}, tt.err)
			}

			res, out := s.call("feedback_list", tt.args)

			if tt.wantErr != "" {
				s.True(res.IsError)
				s.Equal(tt.wantErr, text(res))

				return
			}
			s.False(res.IsError)
			s.JSONEq(s.jsonOf(map[string]any{"entries": tt.entries, "skipped": tt.skipped}), out)
		})
	}
}
