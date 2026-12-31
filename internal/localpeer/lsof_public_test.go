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

package localpeer_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/command/mocks"
	"github.com/osapi-io/osapi-mcp/internal/localpeer"
)

type LsofPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
}

func TestLsofPublicTestSuite(t *testing.T) {
	suite.Run(t, new(LsofPublicTestSuite))
}

func (s *LsofPublicTestSuite) SetupSubTest() {
	s.runner = mocks.NewMockRunner(gomock.NewController(s.T()))
}

// both is the output of lsof for a connection between two processes of
// this machine: the server on 8765, then the caller.
const both = `p100
cosapi-mcp
Lalice
f9
n127.0.0.1:8765->127.0.0.1:53445
p200
cclaude
Lbob
f12
n127.0.0.1:53445->127.0.0.1:8765
`

func (s *LsofPublicTestSuite) TestWhoIs() {
	tests := []struct {
		name    string
		addr    string
		out     string
		err     error
		noCall  bool
		want    caller.Caller
		wantErr string
	}{
		{
			name: "the process whose socket is the remote address, not the server",
			addr: "127.0.0.1:53445",
			out:  both,
			want: caller.Caller{
				LocalUser: "bob",
				PID:       200,
				Command:   "claude",
				Addr:      "127.0.0.1:53445",
			},
		},
		{
			name: "a caller on IPv6 loopback",
			addr: "[::1]:53446",
			out:  "\np300\nccurl\nLalice\nf3\nn[::1]:53446->[::1]:8765\n",
			want: caller.Caller{LocalUser: "alice", PID: 300, Command: "curl", Addr: "[::1]:53446"},
		},
		{
			name:    "a socket that only the server holds, such as a caller that closed",
			addr:    "127.0.0.1:53445",
			out:     "p100\ncosapi-mcp\nLalice\nf9\nn127.0.0.1:8765->127.0.0.1:53445\n",
			wantErr: "local peer 127.0.0.1:53445: no process of this machine holds it",
		},
		{
			name:    "a process with no login name",
			addr:    "127.0.0.1:53445",
			out:     "p200\ncclaude\nf12\nn127.0.0.1:53445->127.0.0.1:8765\n",
			wantErr: "local peer 127.0.0.1:53445: no process of this machine holds it",
		},
		{
			name:    "a process whose PID is not a number",
			addr:    "127.0.0.1:53445",
			out:     "pabc\ncclaude\nLbob\nf12\nn127.0.0.1:53445->127.0.0.1:8765\n",
			wantErr: `local peer 127.0.0.1:53445: strconv.Atoi: parsing "abc": invalid syntax`,
		},
		{
			name:    "lsof finds nothing",
			addr:    "127.0.0.1:53445",
			err:     &command.ExitError{Name: "lsof", Code: 1},
			wantErr: "local peer 127.0.0.1:53445: lsof exited 1",
		},
		{
			name:    "an address with no port",
			addr:    "127.0.0.1",
			noCall:  true,
			wantErr: "local peer 127.0.0.1: address 127.0.0.1: missing port in address",
		},
		{
			name:    "a port that is not a number",
			addr:    "127.0.0.1:-x",
			noCall:  true,
			wantErr: `local peer 127.0.0.1:-x: "-x" is not a port`,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if !tt.noCall {
				s.runner.EXPECT().
					Run(gomock.Any(), command.Command{
						Name: "lsof",
						Args: []string{
							"-nP",
							"-iTCP:" + tt.addr[strings.LastIndex(tt.addr, ":")+1:],
							"-sTCP:ESTABLISHED",
							"-FpcLn",
						},
					}).
					Return(command.Result{Stdout: []byte(tt.out)}, tt.err)
			}

			got, err := localpeer.Lsof{Runner: s.runner}.WhoIs(context.Background(), tt.addr)

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
