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
	"encoding/json"
	"slices"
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

// requestID is the ID of the request of each row.
const requestID = "teardown-20261206-183000-abcdefghij"

// owner is a caller of the tailnet that approves.
var owner = caller.Caller{Login: "alice@example.com", Node: "phone", Addr: "100.64.0.9:51000"}

type RequestsPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
	fs     *memfs.MemFS
	lab    *lab.Lab
	ended  chan lab.Run
	call   *call
}

func TestRequestsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RequestsPublicTestSuite))
}

func (s *RequestsPublicTestSuite) SetupSubTest() {
	s.runner, s.fs, s.lab = newLab(s.T())
	s.lab.Now = func() time.Time { return started }
	s.ended = make(chan lab.Run, 1)
	s.call = newCall(s.T())
	s.T().Cleanup(lab.SetRandomText(func() string { return "ABCDEFGHIJKLMNOP" }))
}

func (s *RequestsPublicTestSuite) TestRequestTeardown() {
	tests := []struct {
		name    string
		steps   []step
		setup   func()
		wantErr string
	}{
		{
			name:  "the session that holds the lab records a request, and no recipe runs",
			steps: []step{{out: heldBy1139}},
		},
		{
			name:    "a session that does not hold the lab makes no request",
			steps:   []step{{out: heldBy7}},
			wantErr: `the session "osapi-1139" does not hold the lab: "session laptop osapi-7" does`,
		},
		{
			name:    "a directory that cannot be made is an error",
			steps:   []step{{out: heldBy1139}},
			setup:   func() { s.lab.FS = failing(&s.Suite, s.fs, avfs.FnMkdirAll, 0) },
			wantErr: "start the run: disk full",
		},
		{
			name:    "a record that cannot be written is an error",
			steps:   []step{{out: heldBy1139}},
			setup:   func() { s.lab.FS = failing(&s.Suite, s.fs, avfs.FnOpenFile, 0) },
			wantErr: "record the run: disk full",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.setup != nil {
				tt.setup()
			}
			expect(&s.Suite, s.runner, tt.steps)

			got, err := s.lab.RequestTeardown(s.call.ctx, alice, "osapi-1139")

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)
				s.Equal(lab.Run{}, got)

				return
			}
			s.Require().NoError(err)
			want := lab.Run{
				ID: requestID, Kind: "teardown", Session: "osapi-1139", Caller: &alice,
				Status: "requested", Started: started,
			}
			s.Equal(want, got)
			read, err := s.lab.Run(s.call.ctx, requestID)
			s.Require().NoError(err)
			s.Equal(want, read)
			s.Equal("-rw-------", mode(&s.Suite, s.fs, ".lab/runs/"+requestID+"/run.json"))
		})
	}
}

func (s *RequestsPublicTestSuite) TestApprove() {
	teardown := recipe([]string{"ansible-run", "teardown", "-e", "lab_lock_wait=0"})
	request := lab.Run{
		ID: requestID, Kind: "teardown", Session: "osapi-1139", Caller: &alice,
		Status: "requested", Started: started,
	}

	tests := []struct {
		name string
		// change changes the request of the row.
		change func(*lab.Run)
		by     caller.Caller
		// after is the time from the request to the approval.
		after   time.Duration
		steps   []step
		wantEnd string
		wantErr string
		// together is how many owners approve at the same time, when not one.
		together int
	}{
		{
			name:     "approvals at the same time start one run, and the lab refuses each other one",
			by:       owner,
			together: 8,
			wantErr:  requestID + " is not a request that waits for an approval: it is running",
		},
		{
			name:    "an owner starts the teardown, as the session of the request",
			by:      owner,
			after:   time.Hour,
			steps:   []step{{out: heldBy1139}, {cmd: teardown, out: "removed\n"}},
			wantEnd: "ok",
		},
		{
			name:    "the caller that made the request cannot approve it",
			by:      alice,
			wantErr: "the caller that made a request cannot approve it",
		},
		{
			name: "a peer of the tailnet cannot approve its own request through a new connection",
			change: func(r *lab.Run) {
				r.Caller = &caller.Caller{
					Login: owner.Login,
					Node:  owner.Node,
					Addr:  "100.64.0.9:1",
				}
			},
			by:      owner,
			wantErr: "the caller that made a request cannot approve it",
		},
		{
			name:    "a request that names no caller cannot be approved",
			change:  func(r *lab.Run) { r.Caller = nil },
			by:      owner,
			wantErr: "the caller that made a request cannot approve it",
		},
		{
			name:    "a request that is older than an hour is expired",
			by:      owner,
			after:   time.Hour + time.Second,
			wantErr: requestID + " is not a request that waits for an approval: it is expired",
		},
		{
			name:    "a request that ran does not run again",
			change:  func(r *lab.Run) { r.Status = "ok" },
			by:      owner,
			wantErr: requestID + " is not a request that waits for an approval: it is ok",
		},
		{
			name:    "a session that lost the lab cannot remove it",
			by:      owner,
			steps:   []step{{out: heldBy7}},
			wantErr: `the session "osapi-1139" does not hold the lab: "session laptop osapi-7" does`,
		},
		{
			name:    "a request that does not exist is an error",
			change:  func(r *lab.Run) { r.ID = "teardown-1" },
			by:      owner,
			wantErr: `no run "` + requestID + `"`,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			record := request
			if tt.change != nil {
				tt.change(&record)
			}
			data, err := json.Marshal(record)
			s.Require().NoError(err)
			writeFile(s.T(), s.fs, ".lab/runs/"+record.ID+"/run.json", string(data))
			if tt.together > 0 {
				s.approveTogether(tt.by, tt.together, tt.wantErr)

				return
			}
			expect(&s.Suite, s.runner, tt.steps)
			at := started.Add(tt.after)
			s.lab.Now = func() time.Time { return at }

			got, err := s.lab.Approve(
				s.call.ctx,
				tt.by,
				requestID,
				func(r lab.Run) { s.ended <- r },
			)

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)
				s.Equal(lab.Run{}, got)

				return
			}
			s.Require().NoError(err)
			want := request
			want.Status, want.Started, want.Log = "running", at, ".lab/runs/"+requestID+"/log"
			s.Equal(want, got)
			want.Ended, want.Status = &at, tt.wantEnd
			s.Equal(want, <-s.ended)
			spans := s.call.spans(&s.Suite)
			// The request is used up, so a second approval starts nothing.
			_, err = s.lab.Approve(s.call.ctx, tt.by, requestID, nil)
			s.EqualError(err, requestID+" is not a request that waits for an approval: it is ok")
			s.Equal([]string{
				"run.get under tool",
				"run.put under tool",
				"run.put under run.teardown",
				"run.teardown under tool",
			}, spans)
		})
	}
}

// approveTogether approves the request as many times as callers, at the same
// time. One approval starts the run, and each other one gets wantErr.
func (s *RequestsPublicTestSuite) approveTogether(
	by caller.Caller,
	callers int,
	wantErr string,
) {
	arrived, release := make(chan struct{}), make(chan struct{})
	// The runner answers each call, so a second run counts and does not stop
	// the test.
	s.runner.EXPECT().Run(gomock.Any(), gomock.Any()).AnyTimes().
		DoAndReturn(func(_ context.Context, cmd command.Command) (command.Result, error) {
			if cmd.Name == "ssh" {
				<-arrived

				return command.Result{Stdout: []byte(heldBy1139)}, nil
			}
			<-release

			return command.Result{}, nil
		})
	errs, ended := make(chan error, callers), make(chan lab.Run, callers)
	var calls sync.WaitGroup
	for range callers {
		calls.Go(func() {
			_, err := s.lab.Approve(s.call.ctx, by, requestID, func(r lab.Run) { ended <- r })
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
	s.Equal(slices.Repeat([]string{wantErr}, callers-1), got)
}
