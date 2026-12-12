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
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/command"
)

const (
	// maxCommand is the most bytes of a command of Exec.
	maxCommand = 8000
	// maxOutput is the most bytes of the output of a command that Exec keeps.
	maxOutput = 64 << 10
	// execTimeout is how long Exec waits: the 65 seconds of vmShell, and
	// the time that ssh takes.
	execTimeout = 90 * time.Second
)

// vmShell is the shell on a VM that reads a command from stdin. The user of
// ssh has sudo with no password, so systemd runs the shell in a unit of its
// own, with a user that exists only for this unit:
//
//   - DynamicUser makes the user, with a file system that is read-only and a
//     /tmp of its own. With no new privileges, the kernel ignores the setuid
//     bit of sudo and su.
//   - The command opens only a netlink socket, which ss and ip read. With no
//     Unix socket, it cannot ask a daemon of the VM, such as systemd, logind or
//     the broker of osapi, to start a process for it. With no IP, it reaches
//     no port of the VM, the hub or the internet. io_uring, socketpair and a
//     program of a different architecture get a socket past that rule, so the
//     unit permits none of them.
//   - The command cannot make a namespace, where it would have capabilities.
//   - /dev/shm and the IPC objects of the VM are not there, so the command
//     leaves nothing for a different process.
//   - The limits keep the command from a suite that runs on the VM.
//   - timeout stops the command after 60 seconds. When it ends, systemd kills
//     each process that the command left in the background, and RuntimeMaxSec
//     ends the unit if timeout does not.
const vmShell = `exec sudo -n systemd-run --quiet --collect --pipe --wait --working-directory=/ ` +
	`-p DynamicUser=yes -p NoNewPrivileges=yes -p PrivateIPC=yes ` +
	`-p RestrictNamespaces=yes -p RestrictAddressFamilies=AF_NETLINK -p SystemCallArchitectures=native ` +
	`-p "SystemCallFilter=~io_uring_setup io_uring_enter io_uring_register socketpair" ` +
	`-p SystemCallErrorNumber=EPERM ` +
	`-p "InaccessiblePaths=/dev/shm /run/dbus -/run/osapi" ` +
	`-p MemoryMax=128M -p MemorySwapMax=0 -p TasksMax=64 -p CPUQuota=25% ` +
	`-p KillSignal=SIGKILL -p RuntimeMaxSec=70 timeout -k 5 60 sh -s`

// Exec runs one shell command on a VM as a user with no rights, and returns
// its output. The command cannot use sudo, so it cannot change a security
// setting of the VM. The record of the command is a Run, with its caller, which Exec
// writes before the command runs. An exit code that is not zero is a result and not an error.
func (l *Lab) Exec(
	ctx context.Context,
	by caller.Caller,
	vm string,
	script string,
) (ExecResult, error) {
	if _, err := l.pickVMs([]string{vm}); err != nil {
		return ExecResult{}, err
	}
	if strings.TrimSpace(script) == "" {
		return ExecResult{}, errors.New("the command is empty")
	}
	if len(script) > maxCommand {
		return ExecResult{}, fmt.Errorf("the command has more than %d bytes", maxCommand)
	}

	run, err := l.newRun(KindExec)
	if err != nil {
		return ExecResult{}, err
	}
	run.Targets, run.Command, run.Caller = []string{vm}, script, &by
	if err := l.writeRun(ctx, run); err != nil {
		return ExecResult{}, err
	}
	l.live.Store(run.ID, nil)
	defer l.live.Delete(run.ID)

	ctx, cancel := context.WithTimeout(ctx, execTimeout)
	defer cancel()
	// The shell reads the whole block before it runs it, so a command that
	// reads stdin does not read the rest of the script.
	cmd := l.sshCommand(vm, "{\n"+script+"\n} </dev/null\n", vmShell)
	var out capped
	cmd.Output = &out
	_, runErr := l.Runner.Run(ctx, cmd)

	result := ExecResult{Record: run.ID, Output: out.buf.String(), Truncated: out.truncated}
	var exit *command.ExitError
	if errors.As(runErr, &exit) {
		result.ExitCode, runErr = exit.Code, nil
	}
	end := l.Now().UTC()
	run.Ended, run.Status, run.ExitCode = &end, StatusOK, &result.ExitCode
	if runErr != nil {
		run.Status, run.Error, run.ExitCode = StatusFailed, runErr.Error(), nil
	}

	return result, errors.Join(runErr, l.writeRun(ctx, run))
}

// capped keeps the first maxOutput bytes of what a command writes, and reads
// past the rest, so a command cannot fill the memory of the server.
type capped struct {
	buf       bytes.Buffer
	truncated bool
}

func (c *capped) Write(
	p []byte,
) (int, error) {
	keep := p[:min(len(p), maxOutput-c.buf.Len())]
	c.truncated = c.truncated || len(keep) < len(p)
	// The Write of a Buffer returns no error.
	_, _ = c.buf.Write(keep) //nolint:errcheck

	return len(p), nil
}
