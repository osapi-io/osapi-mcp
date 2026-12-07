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

	"github.com/osapi-io/osapi-lab/internal/caller"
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

// Store keeps each entry as one line of JSON in a file. It is safe for
// each goroutine.
type Store struct {
	FS   avfs.VFS
	Path string

	mu sync.Mutex
}

// Add appends the entry to the file, and makes the file when it does not
// exist.
func (s *Store) Add(e Entry) error {
	// An Entry has only strings, an int and a time, which always marshal.
	line, _ := json.Marshal(e) //nolint:errcheck
	line = append(line, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.FS.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return fmt.Errorf("write feedback: %w", err)
	}
	f, err := s.FS.OpenFile(s.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("write feedback: %w", err)
	}
	_, werr := f.Write(line)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		return fmt.Errorf("write feedback: %w", err)
	}

	return nil
}

// List returns the last limit entries, the newest first. A store with no
// file has no entries.
func (s *Store) List(limit int) ([]Entry, error) {
	s.mu.Lock()
	data, err := s.FS.ReadFile(s.Path)
	s.mu.Unlock()
	if errors.Is(err, fs.ErrNotExist) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read feedback: %w", err)
	}

	entries := []Entry{}
	n := 0
	for line := range strings.Lines(string(data)) {
		n++
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("read feedback: line %d: %w", n, err)
		}
		entries = append(entries, e)
	}

	slices.Reverse(entries)
	if len(entries) > limit {
		entries = entries[:limit]
	}

	return entries, nil
}
