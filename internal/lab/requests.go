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

package lab

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/command"
)

// RequestTTL is how long an owner can approve a request. Thus an old request
// cannot start a teardown that nobody expects any more.
const RequestTTL = time.Hour

// RequestTeardown records the request of a caller to run `just teardown`,
// which removes the lab from the hub. It runs nothing: Approve does. The
// session must hold the lab.
func (l *Lab) RequestTeardown(
	ctx context.Context,
	by caller.Caller,
	session string,
) (Run, error) {
	if err := l.ready(ctx, session); err != nil {
		return Run{}, err
	}
	run, err := l.newRun(KindTeardown)
	if err != nil {
		return Run{}, err
	}
	run.Status, run.Session, run.Caller = StatusRequested, session, &by
	if err := l.writeRun(ctx, run); err != nil {
		return Run{}, err
	}

	return run, nil
}

// Approve starts the run of a request, one time, and in the background. It
// refuses the caller that made the request. The session of the request must
// still hold the lab. Approve returns at once, and ended gets the run when it
// ends.
func (l *Lab) Approve(
	ctx context.Context,
	by caller.Caller,
	id string,
	ended func(Run),
) (Run, error) {
	// The lock makes the check of the status and the start one step, so two
	// approvals start one run.
	l.act.Lock()
	defer l.act.Unlock()

	run, err := l.Run(ctx, id)
	if err != nil {
		return Run{}, err
	}
	if run.Status != StatusRequested {
		return Run{}, fmt.Errorf(
			"%s is not a request that waits for an approval: it is %s",
			id,
			run.Status,
		)
	}
	if run.Caller == nil || run.Caller.Same(by) {
		return Run{}, errors.New("the caller that made a request cannot approve it")
	}
	if err := l.ready(ctx, run.Session); err != nil {
		return Run{}, err
	}
	run.Status, run.Started = StatusRunning, l.Now().UTC()

	return l.begin(ctx, run, ended, func(string) []command.Command {
		return []command.Command{
			l.just(run.Session, "ansible-run", "teardown", "-e", "lab_lock_wait=0"),
		}
	})
}
