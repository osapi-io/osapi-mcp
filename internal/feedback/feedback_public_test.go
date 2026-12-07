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

package feedback_test

import (
	"errors"
	"testing"
	"time"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/failfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/feedback"
)

const path = "/lab/.lab/mcp/feedback.log"

var alice = caller.Caller{LocalUser: "alice", PID: 4242, Command: "claude", Addr: "127.0.0.1:1"}

// entry returns an entry at minute m of a day.
func entry(m int) feedback.Entry {
	return feedback.Entry{
		Time:     time.Date(2026, 12, 6, 18, m, 0, 0, time.UTC),
		Caller:   alice,
		Workflow: "find which VM failed a test",
		Instead:  "grep of each log in .lab/int",
		Wish:     "int_summary with the failed VMs first",
		Cost:     "6 commands",
	}
}

type FeedbackPublicTestSuite struct {
	suite.Suite
}

func TestFeedbackPublicTestSuite(t *testing.T) {
	suite.Run(t, new(FeedbackPublicTestSuite))
}

// failOn returns a file system that fails each call of fn.
func failOn(fn avfs.FnVFS) avfs.VFS {
	fs := failfs.New(memfs.New())
	// SetFailFunc fails only for a nil function.
	_ = fs.SetFailFunc( //nolint:errcheck
		func(_ avfs.VFSBase, got avfs.FnVFS, _ *failfs.FailParam) error {
			if got == fn {
				return errors.New("disk full")
			}

			return nil
		})

	return fs
}

func (s *FeedbackPublicTestSuite) TestAdd() {
	tests := []struct {
		name    string
		fs      avfs.VFS
		adds    []feedback.Entry
		want    []feedback.Entry
		wantErr string
	}{
		{
			name: "entries in a file and a directory that did not exist, the newest first",
			fs:   memfs.New(),
			adds: []feedback.Entry{entry(1), entry(2)},
			want: []feedback.Entry{entry(2), entry(1)},
		},
		{
			name:    "a directory that cannot be made",
			fs:      failOn(avfs.FnMkdirAll),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
		{
			name:    "a file that cannot be opened",
			fs:      failOn(avfs.FnOpenFile),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
		{
			name:    "a file that cannot be written",
			fs:      failOn(avfs.FnFileWrite),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
		{
			name:    "a file that cannot be closed",
			fs:      failOn(avfs.FnFileClose),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			store := &feedback.Store{FS: tt.fs, Path: path}

			var err error
			for _, e := range tt.adds {
				err = errors.Join(err, store.Add(e))
			}

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			got, err := store.List(10)
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}

func (s *FeedbackPublicTestSuite) TestList() {
	tests := []struct {
		name    string
		fs      avfs.VFS
		setup   func(store *feedback.Store) error
		limit   int
		want    []feedback.Entry
		wantErr string
	}{
		{
			name:  "no file is no entries",
			fs:    memfs.New(),
			limit: 10,
			want:  []feedback.Entry{},
		},
		{
			name: "the last entries up to the limit, the newest first",
			fs:   memfs.New(),
			setup: func(store *feedback.Store) error {
				return errors.Join(store.Add(entry(1)), store.Add(entry(2)), store.Add(entry(3)))
			},
			limit: 2,
			want:  []feedback.Entry{entry(3), entry(2)},
		},
		{
			name: "a line that is not an entry names its line",
			fs:   memfs.New(),
			setup: func(store *feedback.Store) error {
				if err := store.Add(entry(1)); err != nil {
					return err
				}
				data, err := store.FS.ReadFile(path)
				if err != nil {
					return err
				}

				return store.FS.WriteFile(path, append(data, "not json\n"...), 0o600)
			},
			limit:   10,
			wantErr: "read feedback: line 2: invalid character 'o' in literal null (expecting 'u')",
		},
		{
			name:    "a file that cannot be read",
			fs:      failOn(avfs.FnReadFile),
			limit:   10,
			wantErr: "read feedback: disk full",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			store := &feedback.Store{FS: tt.fs, Path: path}
			if tt.setup != nil {
				s.Require().NoError(tt.setup(store))
			}

			got, err := store.List(tt.limit)

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
