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

// Package feedback keeps what the agents of the lab say would help them: a
// workflow that was slow, what they ran in its place, and the tool that they
// wish existed. The owner reads it to decide the next tools of the lab.
package feedback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/avfs/avfs"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

// Entry is one note of feedback.
type Entry struct {
	Time   time.Time     `json:"time"`
	Caller caller.Caller `json:"caller"`
	// Workflow is the work that was slow or hard, such as "find which VM
	// failed a test".
	Workflow string `json:"workflow"`
	// Instead is what the agent ran in place of a tool.
	Instead string `json:"instead,omitempty"`
	// Wish is the tool that the agent wishes existed.
	Wish string `json:"wish"`
	// Cost is what the workflow cost, such as the time or the number of
	// commands.
	Cost string `json:"cost,omitempty"`
}

// DefaultMaxBytes is the most bytes of the file of a Store that sets no
// MaxBytes: about 1300 notes of the largest size.
const DefaultMaxBytes = 10 << 20

// Store keeps each entry as one line of JSON in a file. It is safe for
// each goroutine.
type Store struct {
	FS   avfs.VFS
	Path string
	// MaxBytes is the most bytes of the file. Add refuses a note that goes
	// over it, so a caller in a loop cannot fill the disk. 0 is
	// DefaultMaxBytes.
	MaxBytes int64

	mu sync.Mutex
}

// List is what List gives.
type List struct {
	// Entries are the notes, the newest first.
	Entries []Entry
	// Skipped is the number of lines that are not a note, such as a line
	// that a crash cut. List reads past them.
	Skipped int
}

// Add appends the entry to the file, and makes the file when it does not
// exist. When the last line of the file has no end, such as after a crash,
// the entry starts on a new line.
func (s *Store) Add(
	ctx context.Context,
	e Entry,
) (err error) {
	_, span := tracing.Start(ctx, "feedback.add")
	defer func() { tracing.Status(span, err); span.End() }()

	// A time after the year 9999 does not marshal.
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("write feedback: %w", err)
	}
	line = append(line, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.FS.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return fmt.Errorf("write feedback: %w", err)
	}
	f, err := s.FS.OpenFile(s.Path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("write feedback: %w", err)
	}
	werr := s.append(f, line)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		return fmt.Errorf("write feedback: %w", err)
	}

	return nil
}

// append writes line at the end of f, after a newline when the file does
// not end with one, if the file has room for it.
func (s *Store) append(
	f avfs.File,
	line []byte,
) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	if size > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, size-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	maxBytes := s.MaxBytes
	if maxBytes == 0 {
		maxBytes = DefaultMaxBytes
	}
	if size+int64(len(line)) > maxBytes {
		return fmt.Errorf(
			"the file has %d bytes, and a note may not take it over %d: the owner empties it",
			size,
			maxBytes,
		)
	}
	_, err = f.Write(line)

	return err
}

// List returns the last limit entries, the newest first. A store with no
// file has no entries. A blank line is not a note. A line that is not a
// note counts in Skipped, and List reads on.
func (s *Store) List(
	ctx context.Context,
	limit int,
) (_ List, err error) {
	_, span := tracing.Start(ctx, "feedback.list")
	defer func() { tracing.Status(span, err); span.End() }()

	s.mu.Lock()
	data, err := s.FS.ReadFile(s.Path)
	s.mu.Unlock()
	if errors.Is(err, fs.ErrNotExist) {
		return List{Entries: []Entry{}}, nil
	}
	if err != nil {
		return List{}, fmt.Errorf("read feedback: %w", err)
	}

	out := List{Entries: []Entry{}}
	for line := range strings.Lines(string(data)) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			out.Skipped++

			continue
		}
		out.Entries = append(out.Entries, e)
	}

	slices.Reverse(out.Entries)
	if len(out.Entries) > limit {
		out.Entries = out.Entries[:limit]
	}

	return out, nil
}
