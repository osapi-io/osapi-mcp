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
	"slices"

	"github.com/osapi-io/osapi-mcp/internal/command"
)

// TakeSession takes the lock of the hub for a session, as `just lock` does,
// and returns the lock. It does not wait: it refuses while a different run or
// session holds the lab.
func (l *Lab) TakeSession(
	ctx context.Context,
	name string,
) (Lock, error) {
	if !namePattern.MatchString(name) {
		return Lock{}, fmt.Errorf("%q is not a name of a session", name)
	}
	l.act.Lock()
	defer l.act.Unlock()

	// A recipe that stops in the middle can leave a lock with no holder, so a
	// caller that goes away does not stop it.
	ctx = context.WithoutCancel(ctx)
	res, runErr := l.Runner.Run(ctx, l.lockCommand(name))
	lock, err := l.Lock(ctx)
	if runErr != nil {
		if err == nil && lock.Held && lock.Session != name {
			return Lock{}, fmt.Errorf("the lab is held by %q", lock.Holder)
		}

		return Lock{}, recipeError("take the lab", res, runErr, err)
	}
	if err != nil {
		return Lock{}, err
	}

	return lock, nil
}

// GiveBackSession gives back the lock that a session holds, as `just unlock`
// does, and returns the lock after it. It refuses while a run is in progress.
func (l *Lab) GiveBackSession(
	ctx context.Context,
	name string,
) (Lock, error) {
	l.act.Lock()
	defer l.act.Unlock()

	if err := l.ready(ctx, name); err != nil {
		return Lock{}, err
	}
	ctx = context.WithoutCancel(ctx) // As in TakeSession.
	if res, err := l.Runner.Run(ctx, l.just(name, "unlock", name)); err != nil {
		return Lock{}, recipeError("give back the lab", res, err, nil)
	}
	lock, err := l.Lock(ctx)
	if err != nil {
		return Lock{}, err
	}
	// The recipe gives back only a lock of this machine, and says nothing
	// when it does not.
	if lock.Session == name {
		return Lock{}, fmt.Errorf("the lab is still held by %q", lock.Holder)
	}

	return lock, nil
}

// recipeError returns the error of a recipe that failed. The text of an
// ExitError has the stderr of the recipe, so the stderr goes to the output,
// and Err has only the program and its exit code. after is an error of the
// work after the recipe, or nil.
func recipeError(
	what string,
	res command.Result,
	err error,
	after error,
) *RecipeError {
	var exit *command.ExitError
	if errors.As(err, &exit) {
		err = &command.ExitError{Name: exit.Name, Code: exit.Code}
	}

	return &RecipeError{
		Err:    errors.Join(fmt.Errorf("%s: %w", what, err), after),
		Output: tail(slices.Concat(res.Stdout, res.Stderr)),
	}
}

// Error is the error, then the output.
func (e *RecipeError) Error() string {
	if e.Output == "" {
		return e.Err.Error()
	}

	return e.Err.Error() + "\n" + e.Output
}

// Unwrap returns the error with no output.
func (e *RecipeError) Unwrap() error {
	return e.Err
}

// ready refuses when the session does not hold the lab, or when a run is in
// progress.
func (l *Lab) ready(
	ctx context.Context,
	session string,
) error {
	if !namePattern.MatchString(session) {
		return fmt.Errorf("%q is not a name of a session", session)
	}
	if run := l.active.Load(); run != nil {
		return fmt.Errorf("the run %s is still in progress", run.ID)
	}
	lock, err := l.Lock(ctx)
	if err != nil {
		return err
	}
	if !lock.Held {
		return fmt.Errorf("the session %q does not hold the lab: nobody does", session)
	}
	if lock.Session != session {
		return fmt.Errorf("the session %q does not hold the lab: %q does", session, lock.Holder)
	}

	return nil
}

// lockCommand takes the lock for a session, or keeps the lock that it holds
// and starts its time again. It fails at once when the lab is held: `just
// lock` waits with no limit.
func (l *Lab) lockCommand(
	session string,
) command.Command {
	return l.just(session, "ansible-run", "lock", "-e", "lab_lock_wait=0")
}

// just runs a recipe of the checkout as a session.
func (l *Lab) just(
	session string,
	args ...string,
) command.Command {
	return command.Command{
		Name: "mise",
		Args: append([]string{"exec", "--", "just"}, args...),
		Dir:  l.Dir,
		Env:  []string{"LAB_SESSION=" + session},
	}
}
