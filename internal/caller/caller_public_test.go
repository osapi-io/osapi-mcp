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

type CallerPublicTestSuite struct {
	suite.Suite
}

func TestCallerPublicTestSuite(t *testing.T) {
	suite.Run(t, new(CallerPublicTestSuite))
}

func (s *CallerPublicTestSuite) TestSame() {
	peer := caller.Caller{Login: "alice@example.com", Node: "laptop", Addr: "100.64.0.2:51000"}
	tagged := caller.Caller{Node: "runner", Tags: []string{"tag:ci"}, Addr: "100.64.0.3:51000"}
	local := caller.Caller{
		LocalUser: "alice",
		PID:       4242,
		Command:   "claude",
		Addr:      "127.0.0.1:51000",
	}
	with := func(c caller.Caller, edit func(*caller.Caller)) caller.Caller {
		edit(&c)

		return c
	}

	tests := []struct {
		name string
		a, b caller.Caller
		want bool
	}{
		{
			name: "a peer in a different connection",
			a:    peer,
			b:    with(peer, func(c *caller.Caller) { c.Addr = "100.64.0.2:51001" }),
			want: true,
		},
		{
			name: "a process in a different connection",
			a:    local,
			b:    with(local, func(c *caller.Caller) { c.Addr = "127.0.0.1:51001" }),
			want: true,
		},
		{name: "a tagged peer", a: tagged, b: tagged, want: true},
		{
			name: "a different user on the same node",
			a:    peer,
			b:    with(peer, func(c *caller.Caller) { c.Login = "bob@example.com" }),
		},
		{
			name: "a different node of the same user",
			a:    peer,
			b:    with(peer, func(c *caller.Caller) { c.Node = "desktop" }),
		},
		{
			name: "a tagged peer with a different tag",
			a:    tagged,
			b:    with(tagged, func(c *caller.Caller) { c.Tags = []string{"tag:web"} }),
		},
		{
			name: "a different process of the same user",
			a:    local,
			b:    with(local, func(c *caller.Caller) { c.PID = 4243 }),
		},
		{
			name: "a different program with the same process ID",
			a:    local,
			b:    with(local, func(c *caller.Caller) { c.Command = "curl" }),
		},
		{
			name: "a different user of the machine",
			a:    local,
			b:    with(local, func(c *caller.Caller) { c.LocalUser = "bob" }),
		},
		{name: "a peer and a process", a: peer, b: local},
		{name: "two callers with no name"},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.want, tt.a.Same(tt.b))
			s.Equal(tt.want, tt.b.Same(tt.a))
		})
	}
}
