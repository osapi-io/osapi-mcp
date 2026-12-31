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
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/failfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/command/mocks"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

// started is the clock of each run.
var started = time.Date(2026, 12, 6, 18, 30, 0, 0, time.UTC)

// worktrees is what git answers about the worktrees of osapi.
const worktrees = "worktree /osapi\nHEAD 0123\nbranch refs/heads/main\n\nworktree /osapi-1139\nHEAD 4567\n\n" +
	"worktree /my osapi\nHEAD 89ab\n"

// listWorktrees is the command that lists the worktrees of osapi.
var listWorktrees = &command.Command{
	Name: "git", Args: []string{"-C", "/osapi", "worktree", "list", "--porcelain"}, Dir: labDir,
}

type RunsPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
	fs     *memfs.MemFS
	lab    *lab.Lab
	// ended gets each run that ends.
	ended chan lab.Run
	// call is the call of a tool that runs the row.
	call *call
}

func TestRunsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RunsPublicTestSuite))
}

func (s *RunsPublicTestSuite) SetupSubTest() {
	s.runner, s.fs, s.lab = newLab(s.T())
	s.lab.Now = func() time.Time { return started }
	s.ended = make(chan lab.Run, 1)
	s.call = newCall(s.T())
	s.T().Cleanup(lab.SetRandomText(func() string { return "ABCDEFGHIJKLMNOP" }))
	writeFile(s.T(), s.fs, "ansible/group_vars/all.yml", groupVars)
}

// end returns the run that ended.
func (s *RunsPublicTestSuite) end() lab.Run {
	select {
	case run := <-s.ended:
		return run
	case <-time.After(5 * time.Second):
		s.FailNow("the run did not end")

		return lab.Run{}
	}
}

// failOn makes the file system of the lab fail as failing does.
func (s *RunsPublicTestSuite) failOn(
	fn avfs.FnVFS,
	pass int,
) {
	s.lab.FS = failing(&s.Suite, s.fs, fn, pass)
}

// failing returns base as a file system that fails the calls of fn after the
// first ones, as many as pass.
func failing(
	s *suite.Suite,
	base *memfs.MemFS,
	fn avfs.FnVFS,
	pass int,
) avfs.VFS {
	fs := failfs.New(base)
	s.Require().NoError(fs.SetFailFunc(
		func(_ avfs.VFSBase, got avfs.FnVFS, _ *failfs.FailParam) error {
			if got != fn {
				return nil
			}
			pass--
			if pass >= 0 {
				return nil
			}

			return errors.New("disk full")
		}))

	return fs
}

func (s *RunsPublicTestSuite) TestBump() {
	const id = "bump-20261206-183000-abcdefghij"
	run := lab.Run{
		ID: id, Kind: "bump", Session: "osapi-1139", Status: "running",
		Started: started, Log: ".lab/runs/" + id + "/log",
	}
	bump := recipe([]string{"bump", "-e", "lab_lock_wait=0"})

	tests := []struct {
		name  string
		in    lab.RunInput
		steps []step
		// setup changes the lab of the row.
		setup func()
		want  func(lab.Run) lab.Run
		// wantEnd is the status, and wantEndErr the error, of the run when it
		// ended.
		wantEnd    string
		wantEndErr string
		wantErr    string
		// wantSpans are the spans of the run, in the order of their end.
		wantSpans []string
	}{
		{
			name:    "each target, from the checkout of the lab, with a record for the user of the server only",
			in:      lab.RunInput{Session: "osapi-1139"},
			steps:   []step{{out: heldBy1139}, {cmd: bump, out: "bumped\n"}},
			want:    func(r lab.Run) lab.Run { return r },
			wantEnd: "ok",
			wantSpans: []string{
				"run.put under tool",
				"run.put under run.bump",
				"run.bump under tool",
			},
		},
		{
			name: "a component and a VM, from a worktree of osapi",
			in: lab.RunInput{
				Session:  "osapi-1139",
				Targets:  []string{"controller", "ubuntu-1"},
				Checkout: "/osapi-1139",
			},
			steps: []step{
				{out: heldBy1139},
				{cmd: listWorktrees, out: worktrees},
				{cmd: recipe([]string{
					"bump", "controller", "ubuntu-1",
					"-e", "lab_lock_wait=0", "-e", "lab_osapi_dir=/osapi-1139",
				})},
			},
			want: func(r lab.Run) lab.Run {
				r.Targets, r.Checkout = []string{"controller", "ubuntu-1"}, "/osapi-1139"

				return r
			},
			wantEnd: "ok",
			wantSpans: []string{
				"run.put under tool",
				"run.put under run.bump",
				"run.bump under tool",
			},
		},
		{
			name: "a recipe that fails",
			in:   lab.RunInput{Session: "osapi-1139"},
			steps: []step{
				{out: heldBy1139},
				{
					cmd: bump,
					out: "s3cret\n",
					err: &command.ExitError{Name: "mise", Code: 2, Stderr: "s3cret"},
				},
			},
			want:       func(r lab.Run) lab.Run { return r },
			wantEnd:    "failed",
			wantEndErr: "mise exited 2: s3cret",
			wantSpans: []string{
				"run.put under tool", "run.put under run.bump", "run.bump under tool failed",
			},
		},
		{
			name:       "an end that the server cannot record fails the run",
			in:         lab.RunInput{Session: "osapi-1139"},
			setup:      func() { s.failOn(avfs.FnRename, 1) },
			steps:      []step{{out: heldBy1139}, {cmd: bump}},
			want:       func(r lab.Run) lab.Run { return r },
			wantEnd:    "failed",
			wantEndErr: "record the run: disk full",
			wantSpans: []string{
				"run.put under tool", "run.put under run.bump failed", "run.bump under tool failed",
			},
		},
		{
			name: "a target that is not of the lab",
			in: lab.RunInput{
				Session: "osapi-1139",
				Targets: []string{"ubuntu-1", "x; reboot"},
			},
			wantErr: `"x; reboot" is not a target of bump: use one of [nats controller ui jaeger hub vms client ubuntu-1 fedora-1]`,
		},
		{
			name: "an option of Ansible as a target",
			in: lab.RunInput{
				Session: "osapi-1139",
				Targets: []string{"-e", "lab_lock_break=true"},
			},
			wantErr: `"-e" is not a target of bump: use one of [nats controller ui jaeger hub vms client ubuntu-1 fedora-1]`,
		},
		{
			name:    "a directory that is not a worktree of osapi",
			in:      lab.RunInput{Session: "osapi-1139", Checkout: "/tmp/osapi"},
			steps:   []step{{out: heldBy1139}, {cmd: listWorktrees, out: worktrees}},
			wantErr: `"/tmp/osapi" is not a worktree of the osapi checkout beside the lab`,
		},
		{
			name:    "a worktree with a path that a shell would split",
			in:      lab.RunInput{Session: "osapi-1139", Checkout: "/my osapi"},
			steps:   []step{{out: heldBy1139}, {cmd: listWorktrees, out: worktrees}},
			wantErr: `"/my osapi" is not a worktree of the osapi checkout beside the lab`,
		},
		{
			name: "no checkout of osapi beside the lab",
			in:   lab.RunInput{Session: "osapi-1139", Checkout: "/osapi-1139"},
			steps: []step{
				{out: heldBy1139},
				{cmd: listWorktrees, err: &command.ExitError{Name: "git", Code: 128}},
			},
			wantErr: "list the worktrees of osapi: git exited 128",
		},
		{
			name:    "a session that does not hold the lab",
			in:      lab.RunInput{Session: "osapi-1139"},
			steps:   []step{{out: heldBy7}},
			wantErr: `the session "osapi-1139" does not hold the lab: "session laptop osapi-7" does`,
		},
		{
			name:    "no session",
			in:      lab.RunInput{},
			wantErr: `"" is not a name of a session`,
		},
		{
			name:    "a lab with no group_vars",
			in:      lab.RunInput{Session: "osapi-1139"},
			setup:   func() { s.failOn(avfs.FnReadFile, 0) },
			wantErr: "read the VMs of the lab: disk full",
		},
		{
			name:    "no directory for the run",
			in:      lab.RunInput{Session: "osapi-1139"},
			setup:   func() { s.failOn(avfs.FnMkdirAll, 0) },
			steps:   []step{{out: heldBy1139}},
			wantErr: "start the run: disk full",
		},
		{
			name: "no log for the run",
			in:   lab.RunInput{Session: "osapi-1139"},
			// The read of group_vars opens a file first.
			setup:   func() { s.failOn(avfs.FnOpenFile, 1) },
			steps:   []step{{out: heldBy1139}},
			wantErr: "start the run: disk full",
		},
		{
			name: "a run that the server cannot record does not start",
			in:   lab.RunInput{Session: "osapi-1139"},
			// The reads of group_vars and the log open a file first.
			setup:     func() { s.failOn(avfs.FnOpenFile, 2) },
			steps:     []step{{out: heldBy1139}},
			wantErr:   "record the run: disk full",
			wantSpans: []string{"run.put under tool failed"},
		},
		{
			name: "a run whose time does not marshal does not start",
			in:   lab.RunInput{Session: "osapi-1139"},
			setup: func() {
				s.lab.Now = func() time.Time { return time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) }
			},
			steps:     []step{{out: heldBy1139}},
			wantErr:   "record the run: json: error calling MarshalJSON for type *time.Time: year outside of range [0,9999]",
			wantSpans: []string{"run.put under tool failed"},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.setup != nil {
				tt.setup()
			}
			expect(&s.Suite, s.runner, tt.steps)
			ctx, cancel := context.WithCancel(s.call.ctx)

			got, err := s.lab.Bump(ctx, tt.in, func(r lab.Run) { s.ended <- r })
			// The call ends before the run does.
			cancel()

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)
				s.Equal(lab.Run{}, got)
				s.Equal(tt.wantSpans, s.call.spans(&s.Suite))

				return
			}
			s.Require().NoError(err)
			want := tt.want(run)
			s.Equal(want, got)
			want.Ended, want.Status, want.Error = &started, tt.wantEnd, tt.wantEndErr
			s.Equal(want, s.end())
			s.Equal(tt.wantSpans, s.call.spans(&s.Suite))
			// A record can have what a caller typed, and a log what a recipe
			// printed, so only the user of the server reads them.
			s.Equal([]string{"drwx------", "-rw-------", "-rw-------"}, []string{
				mode(&s.Suite, s.fs, ".lab/runs/"+id),
				mode(&s.Suite, s.fs, ".lab/runs/"+id+"/run.json"),
				mode(&s.Suite, s.fs, ".lab/runs/"+id+"/log"),
			})
		})
	}
}

// mode returns the mode of a file or a directory of the checkout, as ls shows
// it.
func mode(
	s *suite.Suite,
	fs *memfs.MemFS,
	name string,
) string {
	info, err := fs.Stat(filepath.Join(labDir, name))
	s.Require().NoError(err)

	return info.Mode().String()
}

func (s *RunsPublicTestSuite) TestInt() {
	const id = "int-20261206-183000-abcdefghij"
	run := lab.Run{
		ID: id, Kind: "int", Session: "osapi-1139", Status: "running",
		Started: started, Log: ".lab/runs/" + id + "/log",
	}
	intDir := "LAB_INT_DIR=.lab/runs/" + id + "/int"

	tests := []struct {
		name  string
		in    lab.RunInput
		steps []step
		// noVars is a lab with no group_vars.
		noVars     bool
		want       func(lab.Run) lab.Run
		wantEnd    string
		wantEndErr string
		wantErr    string
		// wantSpans are the spans of the run, in the order of their end.
		wantSpans []string
	}{
		{
			name: "the whole suite keeps the lock of the session first",
			in:   lab.RunInput{Session: "osapi-1139"},
			steps: []step{
				{out: heldBy1139},
				{cmd: takeLock},
				{cmd: recipe([]string{"int"}, intDir)},
			},
			want:    func(r lab.Run) lab.Run { return r },
			wantEnd: "ok",
			wantSpans: []string{
				"run.put under tool",
				"run.put under run.int",
				"run.int under tool",
			},
		},
		{
			name: "some VMs and clients, from a worktree of osapi",
			in: lab.RunInput{
				Session:  "osapi-1139",
				Targets:  []string{"fedora-1"},
				Clients:  []string{"cli", "sdk"},
				Checkout: "/osapi-1139",
			},
			steps: []step{
				{out: heldBy1139},
				{cmd: listWorktrees, out: worktrees},
				{cmd: takeLock},
				{cmd: recipe(
					[]string{
						"int",
						"fedora-1",
					},
					intDir,
					"LAB_INT_CLIENTS=cli sdk",
					"LAB_OSAPI=/osapi-1139",
				)},
			},
			want: func(r lab.Run) lab.Run {
				r.Targets, r.Clients = []string{"fedora-1"}, []string{"cli", "sdk"}
				r.Checkout = "/osapi-1139"

				return r
			},
			wantEnd: "ok",
			wantSpans: []string{
				"run.put under tool",
				"run.put under run.int",
				"run.int under tool",
			},
		},
		{
			name: "a lab that a different session took does not run the suite",
			in:   lab.RunInput{Session: "osapi-1139"},
			steps: []step{
				{out: heldBy1139},
				{cmd: takeLock, err: &command.ExitError{Name: "mise", Code: 2}},
			},
			want:       func(r lab.Run) lab.Run { return r },
			wantEnd:    "failed",
			wantEndErr: "mise exited 2",
			wantSpans: []string{
				"run.put under tool", "run.put under run.int", "run.int under tool failed",
			},
		},
		{
			name:    "a VM that is not of the lab",
			in:      lab.RunInput{Session: "osapi-1139", Targets: []string{"$(reboot)"}},
			wantErr: `"$(reboot)" is not a VM of the lab: use one of [ubuntu-1 fedora-1]`,
		},
		{
			name:    "a client that the suite does not have",
			in:      lab.RunInput{Session: "osapi-1139", Clients: []string{"ui"}},
			wantErr: `"ui" is not a client of the suite: use one of [cli sdk]`,
		},
		{
			name:    "a session that does not hold the lab",
			in:      lab.RunInput{Session: "osapi-1139"},
			steps:   []step{{out: free}},
			wantErr: `the session "osapi-1139" does not hold the lab: nobody does`,
		},
		{
			name:    "a lab with no group_vars",
			in:      lab.RunInput{Session: "osapi-1139"},
			noVars:  true,
			wantErr: "read the VMs of the lab: disk full",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.noVars {
				s.failOn(avfs.FnReadFile, 0)
			}
			expect(&s.Suite, s.runner, tt.steps)

			got, err := s.lab.Int(s.call.ctx, tt.in, func(r lab.Run) { s.ended <- r })

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)
				s.Equal(lab.Run{}, got)
				s.Equal(tt.wantSpans, s.call.spans(&s.Suite))

				return
			}
			s.Require().NoError(err)
			want := tt.want(run)
			s.Equal(want, got)
			want.Ended, want.Status, want.Error = &started, tt.wantEnd, tt.wantEndErr
			s.Equal(want, s.end())
			s.Equal(tt.wantSpans, s.call.spans(&s.Suite))
		})
	}
}

func (s *RunsPublicTestSuite) TestRun() {
	const id = "bump-20261206-183000-abcdefghij"
	const dir = ".lab/runs/" + id
	record := `{"id":"` + id + `","kind":"bump","session":"osapi-1139","status":"running",` +
		`"started":"2026-12-06T18:30:00Z","log":"` + dir + `/log"}`
	run := lab.Run{
		ID: id, Kind: "bump", Session: "osapi-1139", Status: "running", Started: started,
		Log: dir + "/log",
	}

	tests := []struct {
		name  string
		check func()
	}{
		{
			name: "a run in progress, which refuses a next run and the end of the session, then its end",
			check: func() {
				release := make(chan struct{})
				expect(&s.Suite, s.runner, []step{
					{out: heldBy1139},
					{
						cmd:  recipe([]string{"bump", "-e", "lab_lock_wait=0"}),
						out:  "1\n2\n",
						wait: release,
					},
				})
				in := lab.RunInput{Session: "osapi-1139"}
				_, err := s.lab.Bump(s.call.ctx, in, func(r lab.Run) { s.ended <- r })
				s.Require().NoError(err)

				got, err := s.lab.Run(s.call.ctx, id)
				s.NoError(err)
				s.Equal(run, got)

				_, err = s.lab.Int(s.call.ctx, in, nil)
				s.EqualError(err, "the run "+id+" is still in progress")
				_, err = s.lab.GiveBackSession(context.Background(), "osapi-1139")
				s.EqualError(err, "the run "+id+" is still in progress")

				close(release)
				s.end()
				got, err = s.lab.Run(s.call.ctx, id)
				s.NoError(err)
				want := run
				want.Status, want.Ended, want.Tail = "ok", &started, "1\n2"
				s.Equal(want, got)
			},
		},
		{
			name: "calls at the same time start one run, and the lab refuses each other one",
			check: func() {
				arrived, release := make(chan struct{}), make(chan struct{})
				// The runner answers each call, so a second run counts and does
				// not stop the test.
				s.runner.EXPECT().Run(gomock.Any(), gomock.Any()).AnyTimes().
					DoAndReturn(func(_ context.Context, cmd command.Command) (command.Result, error) {
						if cmd.Name == "ssh" {
							<-arrived

							return command.Result{Stdout: []byte(heldBy1139)}, nil
						}
						<-release

						return command.Result{}, nil
					})
				const callers = 8
				errs, ended := make(chan error, callers), make(chan lab.Run, callers)
				var calls sync.WaitGroup
				for range callers {
					calls.Go(func() {
						_, err := s.lab.Bump(
							s.call.ctx,
							lab.RunInput{Session: "osapi-1139"},
							func(r lab.Run) { ended <- r },
						)
						errs <- err
					})
				}
				// The first call reads the lock until each other call came.
				time.Sleep(50 * time.Millisecond)
				close(arrived)
				calls.Wait()
				close(release)

				var got []string
				for range callers {
					if err := <-errs; err != nil {
						got = append(got, err.Error())

						continue
					}
					<-ended
				}
				s.Equal(
					slices.Repeat([]string{"the run " + id + " is still in progress"}, callers-1),
					got,
				)
			},
		},
		{
			name: "a run of a server that stopped is interrupted",
			check: func() {
				writeFile(s.T(), s.fs, dir+"/run.json", record)
				writeFile(s.T(), s.fs, dir+"/log", "half\n")

				got, err := s.lab.Run(s.call.ctx, id)

				s.NoError(err)
				want := run
				want.Status, want.Tail = "interrupted", "half"
				s.Equal(want, got)
				s.Equal([]string{"run.get under tool"}, s.call.spans(&s.Suite))
			},
		},
		{
			name: "the record of a command has the command and no log",
			check: func() {
				writeFile(
					s.T(),
					s.fs,
					".lab/runs/vm_exec-1/run.json",
					`{"id":"vm_exec-1","kind":"vm_exec",`+
						`"targets":["ubuntu-1"],"command":"id","exit_code":0,"status":"ok",`+
						`"started":"2026-12-06T18:30:00Z","ended":"2026-12-06T18:30:00Z"}`,
				)

				got, err := s.lab.Run(context.Background(), "vm_exec-1")

				s.NoError(err)
				s.Equal(lab.Run{
					ID: "vm_exec-1", Kind: "vm_exec", Targets: []string{"ubuntu-1"}, Command: "id",
					ExitCode: new(0), Status: "ok", Started: started, Ended: &started,
				}, got)
			},
		},
		{
			name:  "a run that does not exist",
			check: func() { s.runFails("int-1", `no run "int-1"`) },
		},
		{
			name:  "a path as the ID",
			check: func() { s.runFails("../../etc", `"../../etc" is not a run ID`) },
		},
		{
			name: "a record that the server cannot read",
			check: func() {
				s.failOn(avfs.FnReadFile, 0)
				s.runFails(id, "read the run "+id+": disk full")
			},
		},
		{
			name: "a record that is not JSON",
			check: func() {
				writeFile(s.T(), s.fs, dir+"/run.json", "{")
				s.runFails(id, "read the run "+id+": unexpected end of JSON input")
			},
		},
		{
			name: "a run with no log",
			check: func() {
				writeFile(s.T(), s.fs, dir+"/run.json", record)
				s.failOn(avfs.FnReadFile, 1)
				s.runFails(id, "read the log of the run "+id+": disk full")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, tt.check)
	}
}

// runFails reads a run, and expects the error.
func (s *RunsPublicTestSuite) runFails(
	id string,
	wantErr string,
) {
	got, err := s.lab.Run(s.call.ctx, id)

	s.EqualError(err, wantErr)
	s.Equal(lab.Run{}, got)
	s.Equal([]string{"run.get under tool failed"}, s.call.spans(&s.Suite))
}
