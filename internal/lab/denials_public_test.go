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

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/command/mocks"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type DenialsPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
	fs     *memfs.MemFS
	lab    *lab.Lab
}

func TestDenialsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(DenialsPublicTestSuite))
}

func (s *DenialsPublicTestSuite) SetupSubTest() {
	s.runner, s.fs, s.lab = newLab(s.T())
}

// selinuxRecords are three AVCs of one group, not in the order of their
// time, one of them again from the kernel log, two AVCs of one event with
// one serial, each in its own group, and a line that is no denial.
const selinuxRecords = `type=AVC msg=audit(1796582480.336:669): avc:  denied  { nnp_transition } for  pid=8192 comm="sudo" scontext=system_u:system_r:unconfined_service_t:s0 tcontext=system_u:system_r:container_runtime_t:s0 tclass=process2 permissive=0
type=AVC msg=audit(1796582477.329:667): avc:  denied  { nnp_transition } for  pid=8179 comm="osapi" scontext=system_u:system_r:unconfined_service_t:s0 tcontext=system_u:system_r:container_runtime_t:s0 tclass=process2 permissive=0
audit: type=1400 audit(1796582477.329:667): avc:  denied  { nnp_transition } for  pid=8179 comm="osapi" scontext=system_u:system_r:unconfined_service_t:s0 tcontext=system_u:system_r:container_runtime_t:s0 tclass=process2 permissive=0
type=AVC msg=audit(1796582470.100:600): avc:  denied  { read write } for  pid=8100 comm="chronyd" name="chrony.conf" scontext=system_u:system_r:chronyd_t:s0 tcontext=unconfined_u:object_r:user_tmp_t:s0 tclass=file permissive=1
type=AVC msg=audit(1796582470.100:600): avc:  denied  { add_name } for  pid=8100 comm="chronyd" name="chrony.conf" scontext=system_u:system_r:chronyd_t:s0 tcontext=unconfined_u:object_r:etc_t:s0 tclass=dir permissive=1
type=AVC msg=audit(1796582490.100:671): avc:  denied  { nnp_transition } for  pid=8200 comm="osapi" scontext=system_u:system_r:unconfined_service_t:s0 tcontext=system_u:system_r:container_runtime_t:s0 tclass=process2 permissive=0
kernel: eth0: link up
`

// apparmorRecords are a denial with no audit time, a denial of the same
// group with its time, and a status line of AppArmor.
const apparmorRecords = `apparmor="DENIED" operation="open" profile="/usr/sbin/chronyd" name="/etc/chrony/conf.d/osapi.conf" comm="chronyd" denied_mask="r"
audit: type=1400 audit(1796613557.963:20): apparmor="DENIED" operation="open" class="file" profile="/usr/sbin/chronyd" name="/etc/chrony/conf.d/osapi.conf" pid=429 comm="chronyd" requested_mask="r" denied_mask="r" fsuid=0 ouid=0
audit: type=1400 audit(1796613557.963:3): apparmor="STATUS" operation="profile_load" profile="unconfined" name="example" pid=428 comm="apparmor_parser"
`

func (s *DenialsPublicTestSuite) TestDenials() {
	since := time.Unix(1796500000, 0)
	at := func(sec int64) *time.Time {
		t := time.Unix(sec, 0).UTC()

		return &t
	}

	tests := []struct {
		name    string
		vars    string
		vms     []string
		outs    map[string]command.Result
		errs    map[string]error
		want    []lab.VMDenials
		wantErr string
	}{
		{
			name: "each VM of the lab, grouped, with the largest group first",
			vars: groupVars,
			outs: map[string]command.Result{
				"ubuntu-1": {Stdout: []byte(apparmorRecords)},
				"fedora-1": {Stdout: []byte(selinuxRecords)},
			},
			want: []lab.VMDenials{
				{VM: "ubuntu-1", Denials: []lab.Denial{
					{
						Kind:        "apparmor",
						Source:      "/usr/sbin/chronyd",
						Target:      "/etc/chrony/conf.d/osapi.conf",
						Class:       "open",
						Permissions: "r",
						Count:       2,
						Command:     "chronyd",
						Name:        "/etc/chrony/conf.d/osapi.conf",
						First:       at(1796613557),
						Last:        at(1796613557),
					},
				}},
				{VM: "fedora-1", Denials: []lab.Denial{
					{
						Kind:        "selinux",
						Source:      "system_u:system_r:unconfined_service_t:s0",
						Target:      "system_u:system_r:container_runtime_t:s0",
						Class:       "process2",
						Permissions: "nnp_transition",
						Count:       3,
						Command:     "osapi",
						First:       at(1796582477),
						Last:        at(1796582490),
					},
					{
						Kind:        "selinux",
						Source:      "system_u:system_r:chronyd_t:s0",
						Target:      "unconfined_u:object_r:user_tmp_t:s0",
						Class:       "file",
						Permissions: "read write",
						Count:       1,
						Command:     "chronyd",
						Name:        "chrony.conf",
						Permissive:  true,
						First:       at(1796582470),
						Last:        at(1796582470),
					},
					{
						Kind:        "selinux",
						Source:      "system_u:system_r:chronyd_t:s0",
						Target:      "unconfined_u:object_r:etc_t:s0",
						Class:       "dir",
						Permissions: "add_name",
						Count:       1,
						Command:     "chronyd",
						Name:        "chrony.conf",
						Permissive:  true,
						First:       at(1796582470),
						Last:        at(1796582470),
					},
				}},
			},
		},
		{
			name: "a VM that does not answer keeps its error, and the others their result",
			vars: groupVars,
			vms:  []string{"fedora-1", "ubuntu-1"},
			outs: map[string]command.Result{"ubuntu-1": {}},
			errs: map[string]error{"fedora-1": &command.ExitError{Name: "ssh", Code: 255}},
			want: []lab.VMDenials{
				{VM: "fedora-1", Denials: []lab.Denial{}, Error: "ssh exited 255"},
				{VM: "ubuntu-1", Denials: []lab.Denial{}},
			},
		},
		{
			name:    "a name that is not a VM of the lab",
			vars:    groupVars,
			vms:     []string{"hub"},
			wantErr: `"hub" is not a VM of the lab: the VMs are [ubuntu-1 fedora-1]`,
		},
		{
			name: "a VM name in group_vars that ssh would read as an option never reaches ssh",
			vars: "lab_vms:\n  - name: -oProxyCommand=x\n",
			want: []lab.VMDenials{
				{
					VM:      "-oProxyCommand=x",
					Denials: []lab.Denial{},
					Error:   `"-oProxyCommand=x" is not a host name`,
				},
			},
		},
		{
			name:    "a lab with no group_vars",
			wantErr: "read the VMs of the lab:",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.vars != "" {
				writeFile(s.T(), s.fs, "ansible/group_vars/all.yml", tt.vars)
			}
			for vm := range tt.outs {
				s.expectVM(vm, tt.outs[vm], nil)
			}
			for vm := range tt.errs {
				s.expectVM(vm, command.Result{}, tt.errs[vm])
			}

			got, err := s.lab.Denials(context.Background(), tt.vms, since)

			if tt.wantErr != "" {
				s.ErrorContains(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}

// expectVM expects one read of the denials of vm since the time of the
// test.
func (s *DenialsPublicTestSuite) expectVM(
	vm string,
	res command.Result,
	err error,
) {
	s.runner.EXPECT().
		Run(gomock.Any(), gomock.Cond(func(cmd command.Command) bool { return cmd.Args[6] == vm })).
		DoAndReturn(func(_ context.Context, cmd command.Command) (command.Result, error) {
			s.Equal([]string{
				"-F", "/lab/.lab/ssh/config", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
				vm, "sh", "-s", "--", "1796500000",
			}, cmd.Args)
			s.Contains(string(cmd.Stdin), "ausearch --input-logs")

			return res, err
		})
}
