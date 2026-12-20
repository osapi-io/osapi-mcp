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

type ClientPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
	lab    *lab.Lab
}

func TestClientPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ClientPublicTestSuite))
}

func (s *ClientPublicTestSuite) SetupSubTest() {
	s.runner, _, s.lab = newLab(s.T())
}

// expectClient expects one run of the osapi client of the lab with args.
func (s *ClientPublicTestSuite) expectClient(
	args []string,
	out string,
	err error,
) {
	s.runner.EXPECT().
		Run(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, cmd command.Command) (command.Result, error) {
			s.Equal("/lab/.lab/bin/osapi", cmd.Name)
			s.Equal(
				append([]string{"-f", "/lab/.lab/config/osapi.yaml", "client"}, args...),
				cmd.Args,
			)
			s.Equal(labDir, cmd.Dir)

			return command.Result{Stdout: []byte(out)}, err
		})
}

func (s *ClientPublicTestSuite) TestAgents() {
	started := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		out     string
		err     error
		want    []lab.Agent
		wantErr string
	}{
		{
			name: "each agent with its build",
			out: `{"items":[{"hostname":"ubuntu-1","state":"Ready","version":"v0.3.1","started_at":"2026-12-06T18:00:00Z","fqdn":"ubuntu-1.example.com"},` +
				`{"hostname":"fedora-1","state":"Draining","version":"v0.3.0"}]}`,
			want: []lab.Agent{
				{Hostname: "ubuntu-1", State: "Ready", Version: "v0.3.1", StartedAt: &started},
				{Hostname: "fedora-1", State: "Draining", Version: "v0.3.0"},
			},
		},
		{
			name:    "the controller does not answer",
			err:     &command.ExitError{Name: "osapi", Code: 1, Stderr: "connection refused"},
			wantErr: "list the agents: osapi exited 1: connection refused",
		},
		{
			name:    "output that is not JSON",
			out:     "not json",
			wantErr: "list the agents: decode the output of osapi client:",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.expectClient([]string{"agent", "list", "--json"}, tt.out, tt.err)

			got, err := s.lab.Agents(context.Background())

			if tt.wantErr != "" {
				s.ErrorContains(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}

func (s *ClientPublicTestSuite) TestController() {
	tests := []struct {
		name    string
		out     string
		err     error
		want    lab.Controller
		wantErr string
	}{
		{
			name: "the health of the controller",
			out:  `{"status":"ok","version":"v0.3.1","uptime":"2h","agents":{}}`,
			want: lab.Controller{Status: "ok", Version: "v0.3.1", Uptime: "2h"},
		},
		{
			name:    "the controller does not answer",
			err:     &command.ExitError{Name: "osapi", Code: 1},
			wantErr: "read the health of the controller: osapi exited 1",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.expectClient([]string{"health", "status", "--json"}, tt.out, tt.err)

			got, err := s.lab.Controller(context.Background())

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
