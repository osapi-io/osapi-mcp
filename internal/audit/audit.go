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

// Package audit writes one line for each call of a tool of the lab server:
// who called it, with what input, and how it ended.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

// Entry is one call of a tool.
type Entry struct {
	Time   time.Time       `json:"time"`
	Caller caller.Caller   `json:"caller"`
	Tool   string          `json:"tool"`
	Input  json.RawMessage `json:"input,omitempty"`
	// Withheld are the names of the arguments whose text is not in Input,
	// because a caller can write a secret in it.
	Withheld []string `json:"withheld,omitempty"`
	// Record names what has the rest of the call: the note that keeps the
	// withheld text, or the run.
	Record   string `json:"record,omitempty"`
	Outcome  string `json:"outcome"`
	Error    string `json:"error,omitempty"`
	Duration string `json:"duration,omitempty"`
	// TraceID is the trace of the call, when the server makes spans.
	TraceID string `json:"trace_id,omitempty"`
}

// The outcomes of an Entry.
const (
	// OutcomeStarted is a call that is about to change the lab.
	OutcomeStarted = "started"
	OutcomeOK      = "ok"
	OutcomeError   = "error"
)

// Log writes each entry as one line of JSON. It is safe for each goroutine.
type Log struct {
	mu sync.Mutex
	w  io.Writer
}

// New returns a Log that writes to w, such as a file that it appends to.
func New(
	w io.Writer,
) *Log {
	return &Log{w: w}
}

// Write writes the entry as one line.
func (l *Log) Write(
	ctx context.Context,
	e Entry,
) (err error) {
	_, span := tracing.Start(ctx, "audit.write")
	defer func() { tracing.Status(span, err); span.End() }()

	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("audit entry: %w", err)
	}
	line = append(line, '\n')

	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.w.Write(line); err != nil {
		return fmt.Errorf("write audit entry: %w", err)
	}

	return nil
}
