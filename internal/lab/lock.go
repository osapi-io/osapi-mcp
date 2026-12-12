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
	"fmt"
	"strings"
	"time"
)

// lockScript prints the state of the lock of the hub: free, a lock with no
// holder yet, or held and then the holder file. $1 is the state directory.
const lockScript = `set -u
lock="$1/lock"
if [ -f "$lock/holder" ]; then
  echo held
  cat "$lock/holder"
elif [ -d "$lock" ]; then
  echo starting
else
  echo free
fi
`

// lockTimeout is how long a read of the lock waits for the hub. ssh limits
// only the time to connect, and an acting tool reads the lock while each other
// acting tool waits for it.
const lockTimeout = 30 * time.Second

// Lock reads the holder of the lock of the hub, over SSH.
func (l *Lab) Lock(
	ctx context.Context,
) (Lock, error) {
	ctx, cancel := context.WithTimeout(ctx, lockTimeout)
	defer cancel()
	res, err := l.ssh(ctx, HubHost, lockScript, l.HubState)
	if err != nil {
		return Lock{}, fmt.Errorf("read the lock of the hub: %w", err)
	}

	return parseLock(string(res.Stdout))
}

// parseLock reads the output of lockScript.
func parseLock(
	out string,
) (Lock, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	switch lines[0] {
	case "free":
		return Lock{}, nil
	case "starting":
		// A run made the lock and writes its holder within seconds.
		return Lock{Held: true, Holder: "a run that is starting"}, nil
	case "held":
	default:
		return Lock{}, fmt.Errorf("read the lock of the hub: unexpected output %q", out)
	}

	lock := Lock{Held: true}
	if len(lines) > 1 {
		lock.Holder = lines[1]
	}
	fields := strings.Fields(lock.Holder)
	switch {
	case len(fields) == 3 && fields[0] == "session":
		lock.Machine, lock.Session = fields[1], fields[2]
	case len(fields) == 2:
		lock.Machine, lock.PID = fields[0], fields[1]
	}

	for _, line := range lines[min(2, len(lines)):] {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "build":
			lock.Build = value
		case "since":
			if t, err := time.Parse(time.RFC3339, value); err == nil {
				lock.Since = &t
			}
		}
	}

	return lock, nil
}
