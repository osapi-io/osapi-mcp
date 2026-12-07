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

	"github.com/osapi-io/osapi-lab/internal/github"
)

type PRStatusPublicTestSuite struct {
	serverSuite
}

func TestPRStatusPublicTestSuite(t *testing.T) {
	suite.Run(t, new(PRStatusPublicTestSuite))
}

func (s *PRStatusPublicTestSuite) TestPRStatus() {
	pr := github.PR{
		Repo: "osapi-io/osapi", Number: 42, State: "open", Head: "0123456789abcdef",
		Labels:      []string{"standards-reviewed"},
		Standards:   github.Review{Labelled: true, NamesHead: true},
		ChecksState: "pending",
		Checks:      []github.Check{{Name: "unit 0", Status: "in_progress"}},
	}

	tests := []struct {
		name    string
		args    map[string]any
		err     error
		wantErr string
	}{
		{
			name: "a pull request",
			args: map[string]any{"repo": "osapi", "number": 42},
		},
		{
			name: "a pull request that gh cannot read",
			args: map[string]any{"repo": "osapi", "number": 42},
			err: errors.New(
				"gh api repos/osapi-io/osapi/pulls/42: gh exited 1: HTTP 404: Not Found",
			),
			wantErr: "gh api repos/osapi-io/osapi/pulls/42: gh exited 1: HTTP 404: Not Found",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.gh.EXPECT().PR(gomock.Any(), "osapi", 42).Return(pr, tt.err)

			res, out := s.call("pr_status", tt.args)

			if tt.wantErr != "" {
				s.True(res.IsError)
				s.Equal(tt.wantErr, text(res))

				return
			}
			s.False(res.IsError)
			s.JSONEq(s.jsonOf(pr), out)
		})
	}
}
