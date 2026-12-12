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

package lab_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/command/mocks"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type LockPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
	lab    *lab.Lab
}

func TestLockPublicTestSuite(t *testing.T) {
	suite.Run(t, new(LockPublicTestSuite))
}

func (s *LockPublicTestSuite) SetupSubTest() {
	s.runner, _, s.lab = newLab(s.T())
}

func (s *LockPublicTestSuite) TestLock() {
	since := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		hubState string
		out      string
		err      error
		noCall   bool
		want     lab.Lock
		wantErr  string
	}{
		{
			name: "a free lab",
			out:  "free\n",
			want: lab.Lock{},
		},
		{
			name: "a run that made the lock and has not written its holder",
			out:  "starting\n",
			want: lab.Lock{Held: true, Holder: "a run that is starting"},
		},
		{
			name: "a session holds the lab",
			out:  "held\nsession laptop osapi-1139\nbuild 0123456789\nsince 2026-12-06T18:00:00Z\n",
			want: lab.Lock{
				Held:    true,
				Holder:  "session laptop osapi-1139",
				Session: "osapi-1139",
				Machine: "laptop",
				Build:   "0123456789",
				Since:   &since,
			},
		},
		{
			name: "a run holds the lab",
			out:  "held\nlaptop 4242\nbuild 0123456789\nsince 2026-12-06T18:00:00Z\n",
			want: lab.Lock{
				Held:    true,
				Holder:  "laptop 4242",
				Machine: "laptop",
				PID:     "4242",
				Build:   "0123456789",
				Since:   &since,
			},
		},
		{
			name: "a holder with a time that is not RFC 3339 has no since",
			out:  "held\nlaptop 4242\nsince yesterday\n",
			want: lab.Lock{Held: true, Holder: "laptop 4242", Machine: "laptop", PID: "4242"},
		},
		{
			name: "an empty holder file",
			out:  "held\n",
			want: lab.Lock{Held: true},
		},
		{
			name:    "output that the script does not write",
			out:     "Welcome to the hub\n",
			wantErr: `read the lock of the hub: unexpected output "Welcome to the hub\n"`,
		},
		{
			name:    "the hub does not answer",
			err:     &command.ExitError{Name: "ssh", Code: 255, Stderr: "Connection timed out"},
			wantErr: "read the lock of the hub: ssh exited 255: Connection timed out",
		},
		{
			name:     "a state directory that the remote shell would split",
			hubState: "my state",
			noCall:   true,
			wantErr:  `read the lock of the hub: "my state" is not a safe argument of a remote script`,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.hubState != "" {
				s.lab.HubState = tt.hubState
			}
			if !tt.noCall {
				s.runner.EXPECT().
					Run(gomock.Any(), gomock.Any()).
					DoAndReturn(func(ctx context.Context, cmd command.Command) (command.Result, error) {
						_, limited := ctx.Deadline()
						s.True(limited)
						s.Equal("ssh", cmd.Name)
						s.Equal([]string{
							"-F",
							"/lab/.lab/ssh/config",
							"-o",
							"BatchMode=yes",
							"-o",
							"ConnectTimeout=10",
							"lab-hub",
							"sh",
							"-s",
							"--",
							".osapi-lab",
						}, cmd.Args)
						s.Contains(string(cmd.Stdin), `lock="$1/lock"`)

						return command.Result{Stdout: []byte(tt.out)}, tt.err
					})
			}

			got, err := s.lab.Lock(context.Background())

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
