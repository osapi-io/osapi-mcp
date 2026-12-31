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
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/avfs/avfs"

	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

// bumpTargets are the targets of `just bump` that are not a VM.
var bumpTargets = []string{"nats", "controller", "ui", "jaeger", "hub", "vms", "client"}

// Bump starts `just bump`: it puts a build of osapi into the running
// processes of the targets. It returns at once, and ended gets the run when
// it ends.
func (l *Lab) Bump(
	ctx context.Context,
	in RunInput,
	ended func(Run),
) (Run, error) {
	vms, err := l.VMs()
	if err != nil {
		return Run{}, err
	}
	// The recipe puts the targets into a shell script, so only a known name
	// goes to it.
	if err := known("target of bump", in.Targets, slices.Concat(bumpTargets, vms)); err != nil {
		return Run{}, err
	}

	return l.start(ctx, KindBump, in, ended, func(string) []command.Command {
		args := append([]string{"bump"}, in.Targets...)
		args = append(args, "-e", "lab_lock_wait=0")
		if in.Checkout != "" {
			args = append(args, "-e", "lab_osapi_dir="+in.Checkout)
		}

		return []command.Command{l.just(in.Session, args...)}
	})
}

// Int starts `just int`: the integration suite of osapi on the VMs, with its
// write tests. It returns at once, and ended gets the run when it ends.
// IntSummary reads its result.
func (l *Lab) Int(
	ctx context.Context,
	in RunInput,
	ended func(Run),
) (Run, error) {
	vms, err := l.VMs()
	if err != nil {
		return Run{}, err
	}
	if err := errors.Join(
		known("VM of the lab", in.Targets, vms),
		known("client of the suite", in.Clients, defaultClients),
	); err != nil {
		return Run{}, err
	}

	return l.start(ctx, KindInt, in, ended, func(dir string) []command.Command {
		suite := l.just(in.Session, append([]string{"int"}, in.Targets...)...)
		suite.Env = append(suite.Env, "LAB_INT_DIR="+filepath.Join(dir, "int"))
		if len(in.Clients) > 0 {
			suite.Env = append(suite.Env, "LAB_INT_CLIENTS="+strings.Join(in.Clients, " "))
		}
		if in.Checkout != "" {
			suite.Env = append(suite.Env, "LAB_OSAPI="+in.Checkout)
		}

		// The suite does not touch the lock, so a session that is old goes
		// stale while it runs. The lock recipe starts its time again.
		return []command.Command{l.lockCommand(in.Session), suite}
	})
}

// Run reads a run of Bump or Int, with the end of its log, or the record of a
// command of Exec.
func (l *Lab) Run(
	ctx context.Context,
	id string,
) (_ Run, err error) {
	_, span := tracing.Start(ctx, "run.get")
	defer func() { tracing.Status(span, err); span.End() }()

	if !namePattern.MatchString(id) {
		return Run{}, fmt.Errorf("%q is not a run ID", id)
	}

	// A run writes its end before it stops to be active, so this order never
	// sees a run that ended as interrupted.
	_, live := l.live.Load(id)
	data, err := l.FS.ReadFile(l.runFile(id))
	if errors.Is(err, fs.ErrNotExist) {
		return Run{}, fmt.Errorf("no run %q", id)
	}
	if err != nil {
		return Run{}, fmt.Errorf("read the run %s: %w", id, err)
	}
	var run Run
	if err := json.Unmarshal(data, &run); err != nil {
		return Run{}, fmt.Errorf("read the run %s: %w", id, err)
	}
	if run.Status == StatusRunning && !live {
		run.Status = StatusInterrupted
	}
	if run.Status == StatusRequested && l.Now().Sub(run.Started) > RequestTTL {
		run.Status = StatusExpired
	}

	if run.Log == "" {
		return run, nil
	}
	log, err := l.FS.ReadFile(l.path(run.Log))
	if err != nil {
		return Run{}, fmt.Errorf("read the log of the run %s: %w", id, err)
	}
	run.Tail = tail(log)

	return run, nil
}

// start records a run, and runs its commands in the background, in order,
// until one fails. The session must hold the lab, and no other run can be in
// progress. commands gets the directory of the run, from the checkout.
func (l *Lab) start(
	ctx context.Context,
	kind string,
	in RunInput,
	ended func(Run),
	commands func(dir string) []command.Command,
) (Run, error) {
	l.act.Lock()
	defer l.act.Unlock()

	if err := l.ready(ctx, in.Session); err != nil {
		return Run{}, err
	}
	if in.Checkout != "" {
		if err := l.checkCheckout(ctx, in.Checkout); err != nil {
			return Run{}, err
		}
	}

	run, err := l.newRun(kind)
	if err != nil {
		return Run{}, err
	}
	run.Session, run.Targets, run.Clients, run.Checkout = in.Session, in.Targets, in.Clients, in.Checkout

	return l.begin(ctx, run, ended, commands)
}

// begin records a run as running, and runs its commands in the background. Its
// caller holds act.
func (l *Lab) begin(
	ctx context.Context,
	run Run,
	ended func(Run),
	commands func(dir string) []command.Command,
) (Run, error) {
	dir := filepath.Join(".lab", "runs", run.ID)
	run.Log = filepath.Join(dir, "log")
	log, err := l.FS.OpenFile(l.path(run.Log), os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return Run{}, fmt.Errorf("start the run: %w", err)
	}
	if err := l.writeRun(ctx, run); err != nil {
		return Run{}, errors.Join(err, log.Close())
	}

	l.live.Store(run.ID, nil)
	l.active.Store(&run)
	// The run continues after the call that started it ends.
	go l.run(context.WithoutCancel(ctx), run, log, commands(dir), ended)

	return run, nil
}

// run runs the commands of a run, and records its end.
//
// shortcut: a run has no time limit, so a command that hangs blocks each next
// run until the server starts again. Add a limit when that occurs.
func (l *Lab) run(
	ctx context.Context,
	run Run,
	log avfs.File,
	commands []command.Command,
	ended func(Run),
) {
	ctx, span := tracing.Start(ctx, "run."+run.Kind)
	var err error
	for _, cmd := range commands {
		cmd.Output = log
		if _, err = l.Runner.Run(ctx, cmd); err != nil {
			break
		}
	}
	err = errors.Join(err, log.Close())

	end := l.Now().UTC()
	run.Ended, run.Status = &end, StatusOK
	if err != nil {
		run.Status, run.Error = StatusFailed, err.Error()
	}
	if writeErr := l.writeRun(ctx, run); writeErr != nil {
		err = errors.Join(err, writeErr)
		run.Status, run.Error = StatusFailed, err.Error()
	}
	tracing.Status(span, err)
	span.End()
	l.active.Store(nil)
	l.live.Delete(run.ID)
	ended(run)
}

// randomText makes the random part of the ID of a run. A test replaces it.
var randomText = rand.Text

// newRun returns a run that starts now, and makes its directory. The ID has
// the time and 50 random bits, so runs that start at the same time have their
// own records, and a caller cannot guess the ID of a different one. Mkdir
// fails when the directory exists, so no run writes over a record.
func (l *Lab) newRun(
	kind string,
) (Run, error) {
	started := l.Now().UTC()
	id := kind + "-" + started.Format("20060102-150405") + "-" + strings.ToLower(randomText()[:10])
	if err := l.FS.MkdirAll(l.path(".lab", "runs"), 0o700); err != nil {
		return Run{}, fmt.Errorf("start the run: %w", err)
	}
	if err := l.FS.Mkdir(l.path(".lab", "runs", id), 0o700); err != nil {
		return Run{}, fmt.Errorf("start the run: %w", err)
	}

	return Run{ID: id, Kind: kind, Status: StatusRunning, Started: started}, nil
}

// writeRun replaces the record of a run in one step, so a reader never sees a
// part of it.
func (l *Lab) writeRun(
	ctx context.Context,
	run Run,
) (err error) {
	_, span := tracing.Start(ctx, "run.put")
	defer func() { tracing.Status(span, err); span.End() }()

	// A time after the year 9999 does not marshal.
	data, err := json.Marshal(run)
	if err != nil {
		return fmt.Errorf("record the run: %w", err)
	}
	path := l.runFile(run.ID)
	if err := l.FS.WriteFile(path+".tmp", data, 0o600); err != nil {
		return fmt.Errorf("record the run: %w", err)
	}
	if err := l.FS.Rename(path+".tmp", path); err != nil {
		return fmt.Errorf("record the run: %w", err)
	}

	return nil
}

// runFile is the path of the record of a run.
func (l *Lab) runFile(
	id string,
) string {
	return l.path(".lab", "runs", id, "run.json")
}

// checkCheckout refuses a directory that is not a worktree of the osapi
// checkout beside the checkout of the lab. A run builds and runs the code of
// the directory on this machine.
func (l *Lab) checkCheckout(
	ctx context.Context,
	dir string,
) error {
	res, err := l.Runner.Run(ctx, command.Command{
		Name: "git",
		Args: []string{"-C", l.path("..", "osapi"), "worktree", "list", "--porcelain"},
		Dir:  l.Dir,
	})
	if err != nil {
		return fmt.Errorf("list the worktrees of osapi: %w", err)
	}

	for line := range strings.Lines(string(res.Stdout)) {
		// The recipe puts the path into a shell script.
		if strings.TrimSpace(line) == "worktree "+dir && argPattern.MatchString(dir) {
			return nil
		}
	}

	// The other worktrees are not in the error: the name of one can tell of a
	// fix that is not public.
	return fmt.Errorf("%q is not a worktree of the osapi checkout beside the lab", dir)
}

// known refuses a name that is not in all.
func known(
	what string,
	names []string,
	all []string,
) error {
	for _, name := range names {
		if !slices.Contains(all, name) {
			return fmt.Errorf("%q is not a %s: use one of %v", name, what, all)
		}
	}

	return nil
}
