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
	"cmp"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/command/mocks"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

// What the hub answers about its lock.
const (
	free       = "free\n"
	heldBy1139 = "held\nsession laptop osapi-1139\nbuild 0123456789\nsince 2026-12-06T18:00:00Z\n"
	heldBy7    = "held\nsession laptop osapi-7\n"
)

// since is the time of the lock of heldBy1139.
var since = time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)

// lock1139 is the lock that heldBy1139 is.
var lock1139 = lab.Lock{
	Held: true, Holder: "session laptop osapi-1139", Session: "osapi-1139", Machine: "laptop",
	Build: "0123456789", Since: &since,
}

// step is one command that the lab runs, and what the command answers. A step
// with no cmd is the read of the lock over ssh.
type step struct {
	cmd *command.Command
	out string
	err error
	// stderr is what the command writes to stderr. The text of an ExitError
	// has it too.
	stderr string
	// wait holds the command until it closes, when it is set.
	wait chan struct{}
}

// recipe is the command of a recipe of osapi-lab in the session osapi-1139,
// with more environment.
func recipe(
	args []string,
	env ...string,
) *command.Command {
	return &command.Command{
		Name: "mise",
		Args: append([]string{"exec", "--", "just"}, args...),
		Dir:  labDir,
		Env:  append([]string{"LAB_SESSION=osapi-1139"}, env...),
	}
}

// takeLock is the recipe that takes the lock, or keeps it.
var takeLock = recipe([]string{"ansible-run", "lock", "-e", "lab_lock_wait=0"})

// expect makes the runner answer each step, in order, and no other command.
// A command with an Output writes its output there.
func expect(
	s *suite.Suite,
	runner *mocks.MockRunner,
	steps []step,
) {
	calls := make([]any, 0, len(steps))
	for _, st := range steps {
		calls = append(calls, runner.EXPECT().
			Run(gomock.Any(), gomock.Any()).
			DoAndReturn(func(ctx context.Context, cmd command.Command) (command.Result, error) {
				if err := ctx.Err(); err != nil {
					return command.Result{}, err
				}
				if st.wait != nil {
					<-st.wait
				}
				if st.cmd == nil {
					s.Equal("ssh", cmd.Name)

					return command.Result{Stdout: []byte(st.out)}, st.err
				}
				output := cmd.Output
				cmd.Output = nil
				s.Equal(*st.cmd, cmd)
				if output != nil {
					_, err := output.Write([]byte(st.out))

					return command.Result{}, errors.Join(err, st.err)
				}

				return command.Result{Stdout: []byte(st.out), Stderr: []byte(st.stderr)}, st.err
			}))
	}
	gomock.InOrder(calls...)
}

// auditText returns the text of an error that the audit line has: a recipe
// that failed has its program and its exit code, and no output.
func auditText(
	err error,
) string {
	var recipeErr *lab.RecipeError
	if errors.As(err, &recipeErr) {
		return recipeErr.Unwrap().Error()
	}

	return err.Error()
}

type SessionPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
	fs     *memfs.MemFS
	lab    *lab.Lab
}

func TestSessionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SessionPublicTestSuite))
}

func (s *SessionPublicTestSuite) SetupSubTest() {
	s.runner, s.fs, s.lab = newLab(s.T())
}

func (s *SessionPublicTestSuite) TestTakeSession() {
	exit := &command.ExitError{Name: "mise", Code: 2, Stderr: "s3cret"}

	tests := []struct {
		name    string
		session string
		steps   []step
		want    lab.Lock
		wantErr string
		// wantShort is the error with no output, for a recipe that failed.
		wantShort string
	}{
		{
			name:    "a free lab",
			session: "osapi-1139",
			steps:   []step{{cmd: takeLock}, {out: heldBy1139}},
			want:    lock1139,
		},
		{
			name:    "a different session holds the lab",
			session: "osapi-1139",
			steps:   []step{{cmd: takeLock, err: exit}, {out: heldBy7}},
			wantErr: `the lab is held by "session laptop osapi-7"`,
		},
		{
			name:    "one run holds the lab",
			session: "osapi-1139",
			steps:   []step{{cmd: takeLock, err: exit}, {out: "held\nlaptop 4242\n"}},
			wantErr: `the lab is held by "laptop 4242"`,
		},
		{
			name:    "a recipe that fails on a free lab gives the end of its output",
			session: "osapi-1139",
			steps: []step{
				{cmd: takeLock, out: "the inventory has no hub\n", stderr: "s3cret\n", err: exit},
				{out: free},
			},
			wantErr:   "take the lab: mise exited 2\nthe inventory has no hub\ns3cret",
			wantShort: "take the lab: mise exited 2",
		},
		{
			name:      "a hub that does not answer",
			session:   "osapi-1139",
			steps:     []step{{cmd: takeLock, err: exit}, {err: errors.New("no route")}},
			wantErr:   "take the lab: mise exited 2\nread the lock of the hub: no route",
			wantShort: "take the lab: mise exited 2\nread the lock of the hub: no route",
		},
		{
			name:    "a hub that stops to answer after the recipe",
			session: "osapi-1139",
			steps:   []step{{cmd: takeLock}, {err: errors.New("no route")}},
			wantErr: "read the lock of the hub: no route",
		},
		{
			name:    "a name that a shell would split",
			session: "osapi; reboot",
			wantErr: `"osapi; reboot" is not a name of a session`,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			expect(&s.Suite, s.runner, tt.steps)
			// The caller went away: the recipe still runs to its end.
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			got, err := s.lab.TakeSession(ctx, tt.session)

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)
				s.Equal(cmp.Or(tt.wantShort, tt.wantErr), auditText(err))
			} else {
				s.NoError(err)
			}
			s.Equal(tt.want, got)
		})
	}
}

func (s *SessionPublicTestSuite) TestGiveBackSession() {
	unlock := recipe([]string{"unlock", "osapi-1139"})

	tests := []struct {
		name    string
		session string
		steps   []step
		want    lab.Lock
		wantErr string
		// wantShort is the error with no output, for a recipe that failed.
		wantShort string
	}{
		{
			name:    "the session that holds the lab",
			session: "osapi-1139",
			steps:   []step{{out: heldBy1139}, {cmd: unlock}, {out: free}},
		},
		{
			name:    "a different session holds the lab",
			session: "osapi-1139",
			steps:   []step{{out: heldBy7}},
			wantErr: `the session "osapi-1139" does not hold the lab: "session laptop osapi-7" does`,
		},
		{
			name:    "nobody holds the lab",
			session: "osapi-1139",
			steps:   []step{{out: free}},
			wantErr: `the session "osapi-1139" does not hold the lab: nobody does`,
		},
		{
			name:    "a session of the same name on a different machine keeps the lab",
			session: "osapi-1139",
			steps:   []step{{out: heldBy1139}, {cmd: unlock}, {out: heldBy1139}},
			wantErr: `the lab is still held by "session laptop osapi-1139"`,
		},
		{
			name:    "a recipe that fails gives the end of its output",
			session: "osapi-1139",
			steps: []step{
				{out: heldBy1139},
				{
					cmd: unlock, out: "UNREACHABLE\n", stderr: "s3cret\n",
					err: &command.ExitError{Name: "mise", Code: 4, Stderr: "s3cret"},
				},
			},
			wantErr:   "give back the lab: mise exited 4\nUNREACHABLE\ns3cret",
			wantShort: "give back the lab: mise exited 4",
		},
		{
			name:    "a hub that does not answer before the recipe",
			session: "osapi-1139",
			steps:   []step{{err: errors.New("no route")}},
			wantErr: "read the lock of the hub: no route",
		},
		{
			name:    "a hub that does not answer after the recipe",
			session: "osapi-1139",
			steps:   []step{{out: heldBy1139}, {cmd: unlock}, {err: errors.New("no route")}},
			wantErr: "read the lock of the hub: no route",
		},
		{
			name:    "a name that a shell would split",
			session: "osapi; reboot",
			wantErr: `"osapi; reboot" is not a name of a session`,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			expect(&s.Suite, s.runner, tt.steps)

			got, err := s.lab.GiveBackSession(context.Background(), tt.session)

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)
				s.Equal(cmp.Or(tt.wantShort, tt.wantErr), auditText(err))
			} else {
				s.NoError(err)
			}
			s.Equal(tt.want, got)
		})
	}
}
