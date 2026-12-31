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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/failfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/feedback"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

const path = "/lab/.lab/mcp/feedback.log"

var alice = caller.Caller{LocalUser: "alice", PID: 4242, Command: "claude", Addr: "127.0.0.1:1"}

// entry returns an entry at minute m of a day.
func entry(
	m int,
) feedback.Entry {
	return feedback.Entry{
		Time:     time.Date(2026, 12, 6, 18, m, 0, 0, time.UTC),
		Caller:   alice,
		Workflow: "find which VM failed a test",
		Instead:  "curl -H token:s3cret of each log",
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
func (s *FeedbackPublicTestSuite) failOn(
	fn avfs.FnVFS,
) avfs.VFS {
	fs := failfs.New(memfs.New())
	s.Require().NoError(fs.SetFailFunc(
		func(_ avfs.VFSBase, got avfs.FnVFS, _ *failfs.FailParam) error {
			if got == fn {
				return errors.New("disk full")
			}

			return nil
		}))

	return fs
}

func (s *FeedbackPublicTestSuite) TestAdd() {
	// size is the bytes of one entry, with its newline.
	size := int64(len(s.line(entry(1))))

	tests := []struct {
		name     string
		fs       avfs.VFS
		maxBytes int64
		// before is the content of the file before the adds; nil is no
		// file.
		before  []byte
		adds    []feedback.Entry
		want    []feedback.Entry
		wantErr string
	}{
		{
			name: "entries in a file and a directory that did not exist, for the user of the server only",
			fs:   memfs.New(),
			adds: []feedback.Entry{entry(1), entry(2)},
			want: []feedback.Entry{entry(2), entry(1)},
		},
		{
			name:   "an entry after a line that a crash cut starts on a new line",
			fs:     memfs.New(),
			before: []byte(`{"time":"2026-12-06T18:0`),
			adds:   []feedback.Entry{entry(1)},
			want:   []feedback.Entry{entry(1)},
		},
		{
			name:     "an entry that fits the cap to the byte",
			fs:       memfs.New(),
			maxBytes: 2 * size,
			adds:     []feedback.Entry{entry(1), entry(2)},
			want:     []feedback.Entry{entry(2), entry(1)},
		},
		{
			name:     "an entry that goes over the cap",
			fs:       memfs.New(),
			maxBytes: 2*size - 1,
			adds:     []feedback.Entry{entry(1), entry(2)},
			wantErr: fmt.Sprintf(
				"write feedback: the file has %d bytes, and a note may not take it over %d: the owner empties it",
				size,
				2*size-1,
			),
		},
		{
			name:    "an entry whose time does not marshal",
			fs:      memfs.New(),
			adds:    []feedback.Entry{{Time: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}},
			wantErr: "write feedback: json: error calling MarshalJSON for type *time.Time: year outside of range [0,9999]",
		},
		{
			name:    "a directory that cannot be made",
			fs:      s.failOn(avfs.FnMkdirAll),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
		{
			name:    "a file that cannot be opened",
			fs:      s.failOn(avfs.FnOpenFile),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
		{
			name:    "a file whose size cannot be read",
			fs:      s.failOn(avfs.FnFileStat),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
		{
			name:    "a file whose last byte cannot be read",
			fs:      s.failOn(avfs.FnFileReadAt),
			before:  []byte("x"),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
		{
			name:    "a file that cannot be written",
			fs:      s.failOn(avfs.FnFileWrite),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
		{
			name:    "a file that cannot be closed",
			fs:      s.failOn(avfs.FnFileClose),
			adds:    []feedback.Entry{entry(1)},
			wantErr: "write feedback: disk full",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.before != nil {
				s.Require().NoError(tt.fs.MkdirAll(filepath.Dir(path), 0o700))
				s.Require().NoError(tt.fs.WriteFile(path, tt.before, 0o600))
			}
			store := &feedback.Store{FS: tt.fs, Path: path, MaxBytes: tt.maxBytes}

			ctx, spans := s.record()

			var err error
			for _, e := range tt.adds {
				err = errors.Join(err, store.Add(ctx, e))
			}

			s.spans(spans, "feedback.add", len(tt.adds), tt.wantErr != "")
			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			got, err := store.List(context.Background(), 10)
			s.NoError(err)
			s.Equal(tt.want, got.Entries)
			// A note can have what a caller typed, so only the user of the
			// server reads it.
			s.Equal([]string{"-rw-------", "drwx------"}, []string{
				mode(&s.Suite, tt.fs, path), mode(&s.Suite, tt.fs, filepath.Dir(path)),
			})
		})
	}
}

// mode returns the mode of a file or a directory, as ls shows it.
func mode(
	s *suite.Suite,
	fs avfs.VFS,
	name string,
) string {
	info, err := fs.Stat(name)
	s.Require().NoError(err)

	return info.Mode().String()
}

func (s *FeedbackPublicTestSuite) TestList() {
	tests := []struct {
		name string
		fs   avfs.VFS
		// data is the content of the file; nil is no file.
		data        []byte
		limit       int
		want        []feedback.Entry
		wantSkipped int
		wantErr     string
	}{
		{
			name:  "no file is no entries",
			fs:    memfs.New(),
			limit: 10,
			want:  []feedback.Entry{},
		},
		{
			name:  "the last entries up to the limit, the newest first",
			fs:    memfs.New(),
			data:  s.lines(entry(1), entry(2), entry(3)),
			limit: 2,
			want:  []feedback.Entry{entry(3), entry(2)},
		},
		{
			name:  "a blank line is not a note, and does not count",
			fs:    memfs.New(),
			data:  append(append(s.lines(entry(1)), "\n  \n"...), s.lines(entry(2))...),
			limit: 10,
			want:  []feedback.Entry{entry(2), entry(1)},
		},
		{
			name: "a line that a crash cut counts as skipped, and the notes after it stay",
			fs:   memfs.New(),
			data: append(
				append(s.lines(entry(1)), `{"time":"2026-12-06T18:0`+"\n"...),
				s.lines(entry(2))...,
			),
			limit:       10,
			want:        []feedback.Entry{entry(2), entry(1)},
			wantSkipped: 1,
		},
		{
			name:    "a file that cannot be read",
			fs:      s.failOn(avfs.FnReadFile),
			limit:   10,
			wantErr: "read feedback: disk full",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.data != nil {
				s.Require().NoError(tt.fs.MkdirAll(filepath.Dir(path), 0o700))
				s.Require().NoError(tt.fs.WriteFile(path, tt.data, 0o600))
			}
			store := &feedback.Store{FS: tt.fs, Path: path}

			ctx, spans := s.record()

			got, err := store.List(ctx, tt.limit)

			s.spans(spans, "feedback.list", 1, tt.wantErr != "")
			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got.Entries)
			s.Equal(tt.wantSkipped, got.Skipped)
		})
	}
}

// record returns the context of a call of a tool, and what records its spans
// until the row ends.
func (s *FeedbackPublicTestSuite) record() (context.Context, *tracetest.SpanRecorder) {
	spans := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	s.T().Cleanup(func() { otel.SetTracerProvider(previous) })
	ctx, _ := tracing.Root(context.Background(), "tool.feedback")

	return ctx, spans
}

// spans expects count spans of one name. The last one failed when failed is
// true, and no other one. No span has the text of a note.
func (s *FeedbackPublicTestSuite) spans(
	recorder *tracetest.SpanRecorder,
	name string,
	count int,
	failed bool,
) {
	got := recorder.Ended()
	s.Require().Len(got, count)
	for i, span := range got {
		s.Equal(name, span.Name())
		s.Equal(failed && i == count-1, span.Status().Code == codes.Error)
	}
	s.NotContains(fmt.Sprintf("%+v", tracetest.SpanStubsFromReadOnlySpans(got)), "s3cret")
}

// line returns an entry as the store writes it, with its newline.
func (s *FeedbackPublicTestSuite) line(
	e feedback.Entry,
) []byte {
	data, err := json.Marshal(e)
	s.Require().NoError(err)

	return append(data, '\n')
}

// lines returns entries as the store writes them.
func (s *FeedbackPublicTestSuite) lines(
	entries ...feedback.Entry,
) []byte {
	out := make([]byte, 0, len(entries)*512)
	for _, e := range entries {
		out = append(out, s.line(e)...)
	}

	return out
}
