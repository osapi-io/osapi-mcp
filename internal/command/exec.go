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

package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

// stderrLimit is the most of stderr that an ExitError keeps.
const stderrLimit = 2048

// waitDelay is how long Run waits for the output after the program ended or
// the context did. A process that the program started, such as the ssh of a
// ProxyJump, can keep the output open with no end.
var waitDelay = 5 * time.Second

// Exec runs each command as a process of this machine.
type Exec struct{}

// Run starts the program, waits until it ends, and returns its output.
func (Exec) Run(
	ctx context.Context,
	cmd Command,
) (res Result, err error) {
	// The arguments, the environment, the input and the output are not in the
	// span, because each can have a secret in it.
	program := filepath.Base(cmd.Name)
	ctx, span := tracing.Start(
		ctx,
		"exec "+program,
		attribute.String("process.executable.name", program),
	)
	defer func() { tracing.Status(span, err); span.End() }()

	c := exec.CommandContext(ctx, cmd.Name, cmd.Args...)
	c.WaitDelay = waitDelay
	c.Dir = cmd.Dir
	c.Env = append(os.Environ(), cmd.Env...)
	if cmd.Stdin != nil {
		c.Stdin = bytes.NewReader(cmd.Stdin)
	}

	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	c.Stderr = &stderr
	if cmd.Output != nil {
		c.Stdout, c.Stderr = cmd.Output, cmd.Output
	}

	err = c.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		// The program itself succeeded.
		err = nil
	}
	if c.ProcessState != nil {
		span.SetAttributes(attribute.Int("process.exit.code", c.ProcessState.ExitCode()))
	}
	res = Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && ctx.Err() == nil {
		res.ExitCode = exitErr.ExitCode()

		return res, &ExitError{
			Name:   cmd.Name,
			Code:   res.ExitCode,
			Stderr: lastBytes(strings.TrimSpace(stderr.String()), stderrLimit),
		}
	}
	if err != nil {
		return res, fmt.Errorf("run %s: %w", cmd.Name, errors.Join(ctx.Err(), err))
	}

	return res, nil
}

// Error names the program, its exit code and the end of its stderr.
func (e *ExitError) Error() string {
	if e.Stderr == "" {
		return fmt.Sprintf("%s exited %d", e.Name, e.Code)
	}

	return fmt.Sprintf("%s exited %d: %s", e.Name, e.Code, e.Stderr)
}

// lastBytes returns the last n bytes of s.
func lastBytes(
	s string,
	n int,
) string {
	if len(s) <= n {
		return s
	}

	return s[len(s)-n:]
}
