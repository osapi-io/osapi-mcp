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
	"time"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-lab/internal/lab"
)

type DenialsPublicTestSuite struct {
	serverSuite
}

func TestDenialsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(DenialsPublicTestSuite))
}

func (s *DenialsPublicTestSuite) TestDenials() {
	vms := []lab.VMDenials{{VM: "fedora-1", Denials: []lab.Denial{
		{
			Kind:        "selinux",
			Source:      "system_u:system_r:unconfined_service_t:s0",
			Target:      "system_u:system_r:container_runtime_t:s0",
			Class:       "process2",
			Permissions: "nnp_transition",
			Count:       3,
		},
	}}}

	tests := []struct {
		name      string
		args      map[string]any
		wantVMs   []string
		wantSince time.Time
		call      bool
		err       error
		wantErr   string
	}{
		{
			name:      "the last hour of each VM, when the caller gives no time",
			args:      map[string]any{},
			wantSince: now.Add(-time.Hour),
			call:      true,
		},
		{
			name:      "a duration back from now, for the VMs named",
			args:      map[string]any{"vms": []string{"fedora-1"}, "since": "30m"},
			wantVMs:   []string{"fedora-1"},
			wantSince: now.Add(-30 * time.Minute),
			call:      true,
		},
		{
			name:      "an RFC 3339 time in another zone",
			args:      map[string]any{"since": "2026-12-06T09:00:00-08:00"},
			wantSince: time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC),
			call:      true,
		},
		{
			name:    "a time that is not a duration or a time",
			args:    map[string]any{"since": "yesterday"},
			wantErr: `since "yesterday" is not a duration such as 2h, or an RFC 3339 time`,
		},
		{
			name:    "a duration more than a week back",
			args:    map[string]any{"since": "200h"},
			wantErr: `since "200h" is not in the last 168h0m0s`,
		},
		{
			name:    "a time in the future",
			args:    map[string]any{"since": "2026-12-07T00:00:00Z"},
			wantErr: `since "2026-12-07T00:00:00Z" is not in the last 168h0m0s`,
		},
		{
			name:      "a name that is not a VM of the lab",
			args:      map[string]any{"vms": []string{"hub"}},
			wantVMs:   []string{"hub"},
			wantSince: now.Add(-time.Hour),
			call:      true,
			err:       errors.New(`"hub" is not a VM of the lab`),
			wantErr:   `"hub" is not a VM of the lab`,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.call {
				s.lab.EXPECT().Denials(gomock.Any(), tt.wantVMs, tt.wantSince).Return(vms, tt.err)
			}

			res, out := s.call("denials", tt.args)

			if tt.wantErr != "" {
				s.True(res.IsError)
				s.Equal(tt.wantErr, text(res))

				return
			}
			s.False(res.IsError)
			s.JSONEq(s.jsonOf(map[string]any{"since": tt.wantSince, "vms": vms}), out)
		})
	}
}
