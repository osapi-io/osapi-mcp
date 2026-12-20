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
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/osapi-io/osapi-mcp/internal/pattern"
)

// noTests ends the line of go test for a run whose pattern matches no test.
// go test calls that run ok.
const noTests = "[no tests to run]"

// defaultClients are the clients that `just int` runs the suite through.
var defaultClients = []string{"cli", "sdk"}

// tailLines is the number of lines that tail keeps.
const tailLines = 20

var (
	// failPattern is a test that failed, in the output of go test -v.
	failPattern = pattern.New(`^\s*--- FAIL: (\S+) \(`)
	// endPattern is the last line of go test for the package of the suite.
	endPattern = pattern.New(`^(ok|FAIL)\s+\S+\s+(\S+)`)
	// durationPattern is the time that go test reports.
	durationPattern = pattern.New(`^[0-9.]+s$`)
)

// IntSummary reads the logs of a run of the integration suite: each VM
// through each client, with each failure split into new and known. An
// empty runID reads .lab/int, where the last `just int` writes; a runID
// reads .lab/runs/<runID>/int. With no vms, it reads each VM of the lab;
// with no clients, the clients that each VM has a log of, or cli and sdk for a
// VM with no log.
func (l *Lab) IntSummary(
	runID string,
	vms []string,
	clients []string,
) (IntSummary, error) {
	dir := filepath.Join(".lab", "int")
	if runID != "" {
		if !namePattern.MatchString(runID) {
			return IntSummary{}, fmt.Errorf("%q is not a run ID", runID)
		}
		dir = filepath.Join(".lab", "runs", runID, "int")
		if _, err := l.FS.Stat(l.path(dir)); err != nil {
			return IntSummary{}, fmt.Errorf("no run %q: %w", runID, err)
		}
	}

	if len(vms) == 0 {
		var err error
		if vms, err = l.VMs(); err != nil {
			return IntSummary{}, err
		}
	}
	anyClient := len(clients) == 0
	if anyClient {
		clients = defaultClients
	}
	for _, name := range slices.Concat(vms, clients) {
		if !namePattern.MatchString(name) {
			return IntSummary{}, fmt.Errorf("%q is not a name of a VM or a client", name)
		}
	}

	known, err := l.knownFailures()
	if err != nil {
		return IntSummary{}, err
	}

	summary := IntSummary{Dir: dir}
	for _, vm := range vms {
		var results []IntResult
		for _, client := range clients {
			result, err := l.intResult(filepath.Join(dir, vm+"-"+client+".log"), vm, client, known)
			if err != nil {
				return IntSummary{}, err
			}
			results = append(results, result)
		}
		// The VMs of one run share the clients, so a VM can have a log of one
		// client only. The other client is then not missing.
		if anyClient && slices.ContainsFunc(results, hasLog) {
			results = slices.DeleteFunc(results, func(r IntResult) bool { return !hasLog(r) })
		}
		summary.Results = append(summary.Results, results...)
	}

	return summary, nil
}

// hasLog reports whether the suite wrote a log for the result.
func hasLog(
	result IntResult,
) bool {
	return result.Finished != nil
}

// intResult reads the log of the suite on one VM through one client.
func (l *Lab) intResult(
	log string,
	vm string,
	client string,
	known []KnownFailure,
) (IntResult, error) {
	result := IntResult{VM: vm, Client: client, Log: log}

	info, err := l.FS.Stat(l.path(log))
	if errors.Is(err, fs.ErrNotExist) {
		result.Status = "missing"

		return result, nil
	}
	if err != nil {
		return IntResult{}, fmt.Errorf("read %s: %w", log, err)
	}
	finished := info.ModTime().UTC()
	result.Finished = &finished

	data, err := l.FS.ReadFile(l.path(log))
	if err != nil {
		return IntResult{}, fmt.Errorf("read %s: %w", log, err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")

	var failed []string
	ended, passed, recipeFailed := false, false, false
	for _, line := range lines {
		if m := failPattern.FindStringSubmatch(line); m != nil {
			failed = append(failed, m[1])
		}
		if m := endPattern.FindStringSubmatch(line); m != nil {
			ended, passed = true, m[1] == "ok" && !strings.HasSuffix(line, noTests)
			if durationPattern.MatchString(m[2]) {
				result.Duration = m[2]
			}
		}
		if strings.HasPrefix(line, "error: recipe") {
			recipeFailed = true
		}
	}

	for _, test := range leaves(failed) {
		if k, ok := match(known, test, vm, client); ok {
			result.Known = append(result.Known, k)
		} else {
			result.New = append(result.New, test)
		}
	}

	switch {
	case ended && passed && len(failed) == 0:
		result.Status = "pass"
	case ended || recipeFailed || len(failed) > 0:
		result.Status = "fail"
	default:
		result.Status = "incomplete"
	}
	if result.Status == "fail" && len(failed) == 0 {
		result.Tail = tail(data)
	}

	return result, nil
}

// tail returns the last lines of the output of a program.
func tail(
	output []byte,
) string {
	lines := strings.Split(strings.TrimRight(string(output), "\n"), "\n")

	return strings.Join(lines[max(0, len(lines)-tailLines):], "\n")
}

// leaves returns the tests that failed and that have no subtest that
// failed: the parent of a failed subtest fails with it, and names nothing
// new.
func leaves(
	failed []string,
) []string {
	var out []string
	for _, test := range failed {
		leaf := true
		for _, other := range failed {
			if strings.HasPrefix(other, test+"/") {
				leaf = false

				break
			}
		}
		if leaf && !slices.Contains(out, test) {
			out = append(out, test)
		}
	}

	return out
}
