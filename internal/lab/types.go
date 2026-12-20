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
	"sync"
	"sync/atomic"
	"time"

	"github.com/avfs/avfs"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/command"
)

// Lab reads the lab from a checkout of osapi-lab: its `.lab` directory, its
// group_vars, and the hub and the VMs over the SSH config that the lab
// writes. It changes the lab through the recipes of the checkout.
type Lab struct {
	// Dir is the checkout of osapi-lab, where `just` runs.
	Dir string
	// FS reads the files of the checkout.
	FS avfs.VFS
	// Runner runs ssh and the osapi client.
	Runner command.Runner
	// HubState is the state directory of the hub, from the home directory
	// of its user, such as .osapi-lab.
	HubState string
	// Now is the clock of the runs.
	Now func() time.Time

	// act lets one call at a time take or give back the lab, or start a run.
	act sync.Mutex
	// active is the run in progress. It is nil when none runs.
	active atomic.Pointer[Run]
	// live has the ID of each run and each command that did not end.
	live sync.Map
}

// Lock is the holder of the lock of the hub.
type Lock struct {
	// Held is false when no run and no session holds the lab.
	Held bool `json:"held"`
	// Holder is the first line of the holder file, as the lock role wrote
	// it: "session <machine> <name>" or "<machine> <pid>".
	Holder string `json:"holder,omitempty"`
	// Session is the name of the session that holds the lab, such as
	// osapi-1139. It is empty when a single run holds it.
	Session string `json:"session,omitempty"`
	// Machine is the machine of the holder.
	Machine string `json:"machine,omitempty"`
	// PID is the process of ansible-playbook of a run that holds the lab.
	PID string `json:"pid,omitempty"`
	// Build is the build of the holder.
	Build string `json:"build,omitempty"`
	// Since is when the holder took the lock, or the start of the last run
	// of its session.
	Since *time.Time `json:"since,omitempty"`
}

// Agent is one agent that the controller of the lab knows.
type Agent struct {
	Hostname  string     `json:"hostname"`
	State     string     `json:"state"`
	Version   string     `json:"version"`
	StartedAt *time.Time `json:"started_at,omitempty"`
}

// Controller is the health of the controller of the hub.
type Controller struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Uptime  string `json:"uptime"`
}

// Build is the last build of osapi in the checkout, for one OS.
type Build struct {
	OS string `json:"os"`
	// Revision is the branch and the commit, such as main@0123456789.
	Revision string `json:"revision"`
	// Tag is the tag of the images that the build makes.
	Tag string `json:"tag"`
}

// IntResult is the result of the integration suite of osapi on one VM,
// through one client.
type IntResult struct {
	VM     string `json:"vm"`
	Client string `json:"client"`
	// Status is pass, fail, incomplete (the log has no end, as when the
	// suite still runs) or missing (no log).
	Status string `json:"status"`
	// Duration is the time of the suite, as go test reports it.
	Duration string `json:"duration,omitempty"`
	// Finished is the time of the last write to the log.
	Finished *time.Time `json:"finished,omitempty"`
	// New are the failures that known-failures.yaml does not name.
	New []string `json:"new,omitempty"`
	// Known are the failures that known-failures.yaml names, with their
	// issue.
	Known []KnownFailure `json:"known,omitempty"`
	// Tail is the end of a log that failed with no failed test, such as a
	// build error or a run that matched no test.
	Tail string `json:"tail,omitempty"`
	// Log is the path of the log, from the checkout.
	Log string `json:"log"`
}

// KnownFailure is a failure of the suite that has an issue.
type KnownFailure struct {
	// Test is the full name of the test, or the name of a test whose
	// subtests it covers.
	Test string `json:"test" yaml:"test"`
	// Issue is the URL of the issue of the failure.
	Issue string `json:"issue" yaml:"issue"`
	// VMs limits the entry to these VMs. Empty is each VM.
	VMs []string `json:"vms,omitempty" yaml:"vms"`
	// Clients limits the entry to these clients. Empty is each client.
	Clients []string `json:"clients,omitempty" yaml:"clients"`
}

// Denial is a group of denials of SELinux or AppArmor with the same source,
// target, class and permissions.
type Denial struct {
	// Kind is selinux or apparmor.
	Kind string `json:"kind"`
	// Source is the scontext of SELinux, or the profile of AppArmor.
	Source string `json:"source"`
	// Target is the tcontext of SELinux, or the path of AppArmor.
	Target string `json:"target"`
	// Class is the tclass of SELinux, or the operation of AppArmor.
	Class string `json:"class"`
	// Permissions are the permissions that the policy denied.
	Permissions string `json:"permissions"`
	// Count is the number of denials in the group.
	Count int `json:"count"`
	// Command is the comm of the last denial.
	Command string `json:"command,omitempty"`
	// Name is the name or path of the last denial.
	Name string `json:"name,omitempty"`
	// Permissive is true when SELinux only logged the denial.
	Permissive bool       `json:"permissive,omitempty"`
	First      *time.Time `json:"first,omitempty"`
	Last       *time.Time `json:"last,omitempty"`
}

// VMDenials are the denials of one VM.
type VMDenials struct {
	VM      string   `json:"vm"`
	Denials []Denial `json:"denials"`
	// Error is why the VM could not be read.
	Error string `json:"error,omitempty"`
}

// IntSummary is the result of one run of the integration suite.
type IntSummary struct {
	// Dir is the directory of the logs, from the checkout.
	Dir     string      `json:"dir"`
	Results []IntResult `json:"results"`
}

// The kinds of a Run, which are the tools that start them.
const (
	KindBump     = "bump"
	KindInt      = "int"
	KindExec     = "vm_exec"
	KindTeardown = "teardown"
)

// The statuses of a Run.
const (
	// StatusRequested is a run that waits for an owner to approve it, and
	// StatusExpired is one that nobody approved in RequestTTL.
	StatusRequested = "requested"
	StatusExpired   = "expired"
	StatusRunning   = "running"
	StatusOK        = "ok"
	StatusFailed    = "failed"
	// StatusInterrupted is a run whose end the server did not see, because
	// the server stopped first.
	StatusInterrupted = "interrupted"
)

// RunInput is what a run acts on.
type RunInput struct {
	// Session is the name of the session that holds the lab.
	Session string
	// Targets are the targets of bump, or the VMs of int. Empty is each one.
	Targets []string
	// Clients are the clients of int. Empty is cli and sdk.
	Clients []string
	// Checkout is the worktree of osapi to build. Empty is the checkout of
	// the lab.
	Checkout string
}

// RecipeError is a recipe that failed, with the end of its output. The output
// is for the caller, and not for the audit.
type RecipeError struct {
	Err    error
	Output string
}

// Run is the record of one recipe of the lab that the server runs in the
// background, or of one command on a VM.
type Run struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Session  string   `json:"session,omitempty"`
	Targets  []string `json:"targets,omitempty"`
	Clients  []string `json:"clients,omitempty"`
	Checkout string   `json:"checkout,omitempty"`
	// Command is the command of vm_exec, and only the caller that sent it gets
	// it. Caller is who sent the command or made the request, and an owner
	// reads who made a request.
	Command string         `json:"command,omitempty"`
	Caller  *caller.Caller `json:"caller,omitempty"`
	// ExitCode is how the command of vm_exec ended.
	ExitCode *int `json:"exit_code,omitempty"`
	// Status is requested, expired, running, ok, failed or interrupted.
	Status string `json:"status"`
	// Started is the time of the request until an owner approves it.
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended,omitempty"`
	Error   string     `json:"error,omitempty"`
	// Log is the path of the output of the recipe, from the checkout. The
	// record of a command has no output.
	Log string `json:"log,omitempty"`
	// Tail is the end of the log.
	Tail string `json:"tail,omitempty"`
}

// ExecResult is how a command on a VM ended.
type ExecResult struct {
	// Record is the ID of the Run that has the command.
	Record   string `json:"record"    jsonschema:"the ID of the record that has the command, for run_status"`
	ExitCode int    `json:"exit_code" jsonschema:"the exit code; 124 or 137 is a command that ran for too long, and 255 can be ssh that did not reach the VM"`
	// Output is stdout and stderr, as the command wrote them.
	Output string `json:"output" jsonschema:"stdout and stderr, as the command wrote them"`
	// Truncated is true when the command wrote more than Output has.
	Truncated bool `json:"truncated,omitempty" jsonschema:"true when the command wrote more than the output has"`
}
