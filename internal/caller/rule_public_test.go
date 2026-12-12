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

package caller_test

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/internal/caller"
)

type RulePublicTestSuite struct {
	suite.Suite
}

func TestRulePublicTestSuite(t *testing.T) {
	suite.Run(t, new(RulePublicTestSuite))
}

func (s *RulePublicTestSuite) TestValidate() {
	const wantErr = "name a node and its login, or only tags"

	tests := []struct {
		name    string
		rule    caller.Rule
		wantErr string
	}{
		{
			name: "a node and its login",
			rule: caller.Rule{Node: "laptop", Login: "alice@example.com"},
		},
		{name: "tags", rule: caller.Rule{Tags: []string{"tag:ci"}}},
		{name: "nothing", wantErr: wantErr},
		{name: "a login alone", rule: caller.Rule{Login: "alice@example.com"}, wantErr: wantErr},
		{name: "a node alone", rule: caller.Rule{Node: "laptop"}, wantErr: wantErr},
		{name: "an empty tag", rule: caller.Rule{Tags: []string{""}}, wantErr: wantErr},
		{
			name:    "a node with tags",
			rule:    caller.Rule{Node: "laptop", Tags: []string{"tag:ci"}},
			wantErr: wantErr,
		},
		{
			name: "a node and its login with tags",
			rule: caller.Rule{
				Node: "laptop", Login: "alice@example.com", Tags: []string{"tag:ci"},
			},
			wantErr: wantErr,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			err := tt.rule.Validate()

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
		})
	}
}

func (s *RulePublicTestSuite) TestMatch() {
	laptop := caller.Rule{Node: "laptop", Login: "alice@example.com"}
	runner := caller.Rule{Tags: []string{"tag:ci", "tag:lab"}}

	tests := []struct {
		name   string
		rule   caller.Rule
		caller caller.Caller
		want   bool
	}{
		{
			name: "the node with its login",
			rule: laptop,
			caller: caller.Caller{
				Node:  "laptop",
				Login: "alice@example.com",
				Addr:  "100.64.0.2:51000",
			},
			want: true,
		},
		{
			name:   "a different node with the same login",
			rule:   laptop,
			caller: caller.Caller{Node: "server", Login: "alice@example.com"},
		},
		{
			name:   "a node of the same name with a different login",
			rule:   laptop,
			caller: caller.Caller{Node: "laptop", Login: "bob@example.com"},
		},
		{
			name:   "a tagged node of the same name",
			rule:   laptop,
			caller: caller.Caller{Node: "laptop", Tags: []string{"tag:ci"}},
		},
		{
			name:   "a node with each tag and one more",
			rule:   runner,
			caller: caller.Caller{Node: "runner", Tags: []string{"tag:lab", "tag:ci", "tag:web"}},
			want:   true,
		},
		{
			name:   "a node with one of the two tags",
			rule:   runner,
			caller: caller.Caller{Node: "runner", Tags: []string{"tag:ci"}},
		},
		{
			name:   "a node with no tag",
			rule:   runner,
			caller: caller.Caller{Node: "laptop", Login: "alice@example.com"},
		},
		{
			name:   "a process of this machine",
			rule:   laptop,
			caller: caller.Caller{LocalUser: "alice", PID: 4242, Command: "claude"},
		},
		{name: "an empty rule matches no caller with no name"},
		{
			name:   "a login alone matches no caller",
			rule:   caller.Rule{Login: "alice@example.com"},
			caller: caller.Caller{Login: "alice@example.com"},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.want, tt.rule.Match(tt.caller))
		})
	}
}
