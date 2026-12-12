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
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/command/mocks"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

// alice is the caller of each command: an agent on this machine.
var alice = caller.Caller{LocalUser: "alice", PID: 4242, Command: "claude", Addr: "127.0.0.1:1"}

type ExecPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
	fs     *memfs.MemFS
	lab    *lab.Lab
}

func TestExecPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExecPublicTestSuite))
}

func (s *ExecPublicTestSuite) SetupSubTest() {
	s.runner, s.fs, s.lab = newLab(s.T())
	s.lab.Now = func() time.Time { return started }
	writeFile(s.T(), s.fs, "ansible/group_vars/all.yml", groupVars)
	s.T().Cleanup(lab.SetRandomText(func() string { return "ABCDEFGHIJKLMNOP" }))
}

// onVM is the ssh that runs a script on a VM in a unit of its own.
func onVM(
	vm string,
	script string,
) *command.Command {
	return &command.Command{
		Name: "ssh",
		Args: []string{
			"-F",
			"/lab/.lab/ssh/config",
			"-o",
			"BatchMode=yes",
			"-o",
			"ConnectTimeout=10",
			vm,
			`exec sudo -n systemd-run --quiet --collect --pipe --wait --working-directory=/ ` +
				`-p DynamicUser=yes -p NoNewPrivileges=yes -p PrivateIPC=yes ` +
				`-p RestrictNamespaces=yes -p RestrictAddressFamilies=AF_NETLINK -p SystemCallArchitectures=native ` +
				`-p "SystemCallFilter=~io_uring_setup io_uring_enter io_uring_register socketpair" ` +
				`-p SystemCallErrorNumber=EPERM ` +
				`-p "InaccessiblePaths=/dev/shm /run/dbus -/run/osapi" ` +
				`-p MemoryMax=128M -p MemorySwapMax=0 -p TasksMax=64 -p CPUQuota=25% ` +
				`-p KillSignal=SIGKILL -p RuntimeMaxSec=70 timeout -k 5 60 sh -s`,
		},
		Dir:   labDir,
		Stdin: []byte("{\n" + script + "\n} </dev/null\n"),
	}
}

func (s *ExecPublicTestSuite) TestExec() {
	const id = "vm_exec-20261206-183000-abcdefghij"
	// record is the record of a command on ubuntu-1.
	record := func(script string, status string, exit *int, errText string) *lab.Run {
		r := &lab.Run{
			ID: id, Kind: "vm_exec", Targets: []string{"ubuntu-1"}, Command: script,
			Status: status, Started: started, ExitCode: exit, Error: errText, Caller: &alice,
		}
		if status != "running" {
			r.Ended = &started
		}

		return r
	}

	tests := []struct {
		name   string
		vm     string
		script string
		steps  []step
		// fail makes the file system of the row fail.
		fail func()
		want lab.ExecResult
		// record is the record after the command, when it has one.
		record  *lab.Run
		wantErr string
		// wantSpans are the spans of the two writes of the record.
		wantSpans []string
		// check replaces the one call of a row.
		check func()
	}{
		{
			name:   "a command gives its output",
			vm:     "ubuntu-1",
			script: "id -un; echo s3cret",
			steps: []step{
				{cmd: onVM("ubuntu-1", "id -un; echo s3cret"), out: "nobody\ns3cret\n"},
			},
			want:      lab.ExecResult{Record: id, Output: "nobody\ns3cret\n"},
			record:    record("id -un; echo s3cret", "ok", new(0), ""),
			wantSpans: []string{"run.put under tool", "run.put under tool"},
		},
		{
			name:   "a command that fails gives its exit code and its output",
			vm:     "ubuntu-1",
			script: "grep -c none /etc/passwd; exit 1",
			steps: []step{{
				cmd: onVM("ubuntu-1", "grep -c none /etc/passwd; exit 1"), out: "0\n",
				err: &command.ExitError{Name: "ssh", Code: 1},
			}},
			want:      lab.ExecResult{Record: id, ExitCode: 1, Output: "0\n"},
			record:    record("grep -c none /etc/passwd; exit 1", "ok", new(1), ""),
			wantSpans: []string{"run.put under tool", "run.put under tool"},
		},
		{
			name:   "an output that is too long keeps its start",
			vm:     "ubuntu-1",
			script: "yes",
			steps: []step{{
				cmd: onVM("ubuntu-1", "yes"), out: strings.Repeat("y", 70000),
				err: &command.ExitError{Name: "ssh", Code: 124},
			}},
			want: lab.ExecResult{
				Record: id, ExitCode: 124, Output: strings.Repeat("y", 65536), Truncated: true,
			},
			record:    record("yes", "ok", new(124), ""),
			wantSpans: []string{"run.put under tool", "run.put under tool"},
		},
		{
			name:   "an ssh that does not run fails, and its record has the error",
			vm:     "ubuntu-1",
			script: "id",
			steps: []step{{
				cmd: onVM("ubuntu-1", "id"), err: errors.New("run ssh: context deadline exceeded"),
			}},
			want:      lab.ExecResult{Record: id},
			record:    record("id", "failed", nil, "run ssh: context deadline exceeded"),
			wantErr:   "run ssh: context deadline exceeded",
			wantSpans: []string{"run.put under tool", "run.put under tool"},
		},
		{
			name:      "an end that the server cannot record fails the call",
			vm:        "ubuntu-1",
			script:    "id",
			fail:      func() { s.lab.FS = failing(&s.Suite, s.fs, avfs.FnRename, 1) },
			steps:     []step{{cmd: onVM("ubuntu-1", "id"), out: "uid=65534\n"}},
			want:      lab.ExecResult{Record: id, Output: "uid=65534\n"},
			record:    record("id", "running", nil, ""),
			wantErr:   "record the run: disk full",
			wantSpans: []string{"run.put under tool", "run.put under tool failed"},
		},
		{
			name:      "a command that the server cannot record does not run",
			vm:        "ubuntu-1",
			script:    "id",
			fail:      func() { s.lab.FS = failing(&s.Suite, s.fs, avfs.FnRename, 0) },
			wantErr:   "record the run: disk full",
			wantSpans: []string{"run.put under tool failed"},
		},
		{
			name:   "a command does not write over the record of a different one with its ID",
			vm:     "ubuntu-1",
			script: "id",
			fail: func() {
				writeFile(
					s.T(),
					s.fs,
					".lab/runs/"+id+"/run.json",
					s.json(record("first", "ok", new(0), "")),
				)
			},
			record:  record("first", "ok", new(0), ""),
			wantErr: "start the run: mkdir /lab/.lab/runs/" + id + ": file exists",
		},
		{
			name:  "commands at the same time have their own records",
			check: s.atOnce,
		},
		{
			name:    "a machine that is not a VM of the lab",
			vm:      "lab-hub",
			script:  "id",
			wantErr: `"lab-hub" is not a VM of the lab: the VMs are [ubuntu-1 fedora-1]`,
		},
		{
			name:    "an option of ssh as the VM",
			vm:      "-oProxyCommand=id",
			script:  "id",
			wantErr: `"-oProxyCommand=id" is not a VM of the lab: the VMs are [ubuntu-1 fedora-1]`,
		},
		{
			name:    "an empty command",
			vm:      "ubuntu-1",
			script:  " \n",
			wantErr: "the command is empty",
		},
		{
			name:    "a command that is too long",
			vm:      "ubuntu-1",
			script:  strings.Repeat("a", 8001),
			wantErr: "the command has more than 8000 bytes",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.check != nil {
				tt.check()

				return
			}
			if tt.fail != nil {
				tt.fail()
			}
			expect(&s.Suite, s.runner, tt.steps)

			call := newCall(s.T())

			got, err := s.lab.Exec(call.ctx, alice, tt.vm, tt.script)

			s.Equal(tt.wantSpans, call.spans(&s.Suite))
			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)
			} else {
				s.NoError(err)
			}
			s.Equal(tt.want, got)
			data, readErr := s.fs.ReadFile("/lab/.lab/runs/" + id + "/run.json")
			if tt.record == nil {
				s.Error(readErr)

				return
			}
			s.NoError(readErr)
			s.JSONEq(s.json(tt.record), string(data))
		})
	}
}

// atOnce runs commands at the same time, as an agent sends one for each VM, and
// expects a record for each.
func (s *ExecPublicTestSuite) atOnce() {
	const callers = 20
	defer lab.SetRandomText(rand.Text)()
	s.runner.EXPECT().Run(gomock.Any(), gomock.Any()).Times(callers)
	ids := make(chan string, callers)
	var calls sync.WaitGroup
	for range callers {
		calls.Go(func() {
			got, err := s.lab.Exec(context.Background(), alice, "ubuntu-1", "id")
			s.NoError(err)
			ids <- got.Record
		})
	}
	calls.Wait()
	close(ids)

	records := map[string]bool{}
	for id := range ids {
		s.Regexp(`^vm_exec-20261206-183000-[a-z2-7]{10}$`, id)
		records[id] = true
	}
	s.Len(records, callers)
}

// json returns v as JSON.
func (s *ExecPublicTestSuite) json(
	v any,
) string {
	data, err := json.Marshal(v)
	s.Require().NoError(err)

	return string(data)
}
