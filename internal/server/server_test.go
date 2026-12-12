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

package server

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/internal/caller"
)

type ServerTestSuite struct {
	suite.Suite
}

func TestServerTestSuite(t *testing.T) {
	suite.Run(t, new(ServerTestSuite))
}

func (s *ServerTestSuite) TestCallerOf() {
	header := http.Header{}
	header.Set(
		callerHeader,
		`{"login":"alice@example.com","node":"laptop","addr":"100.64.0.2:51000"}`,
	)

	tests := []struct {
		name string
		req  *mcp.CallToolRequest
		want caller.Caller
	}{
		{
			name: "the caller that identify wrote",
			req:  &mcp.CallToolRequest{Extra: &mcp.RequestExtra{Header: header}},
			want: caller.Caller{
				Login: "alice@example.com",
				Node:  "laptop",
				Addr:  "100.64.0.2:51000",
			},
		},
		{
			name: "a request with no HTTP, such as over stdio, has no caller",
			req:  &mcp.CallToolRequest{},
			want: caller.Caller{},
		},
		{
			name: "a header that is not JSON names no caller",
			req: &mcp.CallToolRequest{Extra: &mcp.RequestExtra{Header: http.Header{
				http.CanonicalHeaderKey(callerHeader): []string{"{"},
			}}},
			want: caller.Caller{},
		},
		{
			name: "a request with no header has no caller",
			req:  &mcp.CallToolRequest{Extra: &mcp.RequestExtra{}},
			want: caller.Caller{},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.want, callerOf(tt.req))
		})
	}
}

// TestNamePattern checks the pattern with no server, so a pattern that lets a
// text through fails at once.
func (s *ServerTestSuite) TestNamePattern() {
	pattern := regexp.MustCompile(namePattern)

	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "no name", value: "", want: true},
		{name: "a VM", value: "ubuntu-1", want: true},
		{name: "a path", value: ".lab/mcp/audit.log", want: true},
		{name: "a time with a zone", value: "2026-12-12T10:00:00+00:00", want: true},
		{name: "200 characters", value: strings.Repeat("a", 200), want: true},
		{name: "201 characters", value: strings.Repeat("a", 201)},
		{name: "a sentence", value: "the token is s3cret"},
		{name: "a command", value: "curl -H token:s3cret"},
		{name: "a quote", value: "'s3cret'"},
		{name: "a second line", value: "ubuntu-1\ns3cret"},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.want, pattern.MatchString(tt.value))
		})
	}
}

func (s *ServerTestSuite) TestCallFrom() {
	shared := &call{caller: caller.Caller{Node: "laptop"}}

	tests := []struct {
		name string
		ctx  context.Context
		want *call
	}{
		{
			name: "the call that auditCalls shares with the tool",
			ctx:  context.WithValue(context.Background(), callKey{}, shared),
			want: shared,
		},
		{
			name: "a context of no call has a call with no caller",
			ctx:  context.Background(),
			want: &call{},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.want, callFrom(tt.ctx))
		})
	}
}
