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
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type LabStatusPublicTestSuite struct {
	serverSuite
}

func TestLabStatusPublicTestSuite(t *testing.T) {
	suite.Run(t, new(LabStatusPublicTestSuite))
}

func (s *LabStatusPublicTestSuite) TestLabStatus() {
	since := time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC)
	lock := lab.Lock{
		Held:    true,
		Holder:  "session laptop osapi-1139",
		Session: "osapi-1139",
		Machine: "laptop",
		Since:   &since,
	}
	controller := lab.Controller{Status: "ok", Version: "v0.3.1", Uptime: "2h"}
	agents := []lab.Agent{{Hostname: "ubuntu-1", State: "Ready", Version: "v0.3.1"}}
	builds := []lab.Build{{OS: "darwin", Revision: "main@0123456789", Tag: "0123456789"}}

	tests := []struct {
		name      string
		lockErr   error
		ctrlErr   error
		agents    []lab.Agent
		agentsErr error
		builds    []lab.Build
		buildsErr error
		want      string
	}{
		{
			name:   "each part of the lab",
			agents: agents,
			builds: builds,
			want: s.jsonOf(map[string]any{
				"lock": lock, "controller": controller, "agents": agents, "builds": builds,
			}),
		},
		{
			name:      "the parts that the server read, and an error for each other part",
			lockErr:   errors.New("read the lock of the hub: ssh exited 255"),
			ctrlErr:   errors.New("read the health of the controller: osapi exited 1"),
			agentsErr: errors.New("list the agents: osapi exited 1"),
			buildsErr: errors.New("read the darwin build: permission denied"),
			want: s.jsonOf(map[string]any{
				"lock": lab.Lock{}, "agents": []lab.Agent{}, "builds": []lab.Build{},
				"errors": []string{
					"read the lock of the hub: ssh exited 255",
					"read the health of the controller: osapi exited 1",
					"list the agents: osapi exited 1",
					"read the darwin build: permission denied",
				},
			}),
		},
		{
			name: "a lab with no agent and no build",
			want: s.jsonOf(map[string]any{
				"lock":       lock,
				"controller": controller,
				"agents":     []lab.Agent{},
				"builds":     []lab.Build{},
			}),
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.lockErr != nil {
				s.lab.EXPECT().Lock(gomock.Any()).Return(lab.Lock{}, tt.lockErr)
			} else {
				s.lab.EXPECT().Lock(gomock.Any()).Return(lock, nil)
			}
			s.lab.EXPECT().Controller(gomock.Any()).Return(controller, tt.ctrlErr)
			s.lab.EXPECT().Agents(gomock.Any()).Return(tt.agents, tt.agentsErr)
			s.lab.EXPECT().Builds().Return(tt.builds, tt.buildsErr)

			res, out := s.call("lab_status", map[string]any{})

			s.False(res.IsError)
			s.JSONEq(tt.want, out)
			s.Equal([]audit.Entry{{
				Time: now, Caller: alice, Tool: "lab_status", Input: json.RawMessage(`{}`),
				Outcome: audit.OutcomeOK, Duration: "0s",
			}}, s.audit.entries())
		})
	}
}
