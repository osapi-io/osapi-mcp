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

package server

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/osapi-io/osapi-mcp/internal/lab"
)

// RunStatusInput selects the run to read.
type RunStatusInput struct {
	RunID string `json:"run_id" jsonschema:"the ID that bump or int gave, or the record of vm_exec"`
}

func (s *Server) addRunStatus(
	srv *mcp.Server,
) error {
	return addTool(s, srv, &mcp.Tool{
		Name: "run_status",
		Description: "Read a run of bump, int or teardown: requested (it waits for an owner), expired (nobody approved " +
			"it in an hour), running, ok, failed or interrupted (the server stopped before the run ended), its times, and the end of its output. For the failed tests of int, read " +
			"int_summary. For the record of vm_exec, it gives the VM and the exit code, and the command only to " +
			"the caller that sent it. It changes nothing.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.runStatus)
}

func (s *Server) runStatus(
	ctx context.Context,
	in RunStatusInput,
) (lab.Run, error) {
	run, err := s.Lab.Run(ctx, in.RunID)
	by := callFrom(ctx).caller
	// An owner reads what a request runs and who made it, to approve it.
	if s.mayApprove(by) == nil && run.Kind == lab.KindTeardown {
		return run, err
	}
	// A command can have a secret in it, so only the caller that sent it gets
	// its text. The ID of a record is not a secret: the audit line has it.
	if run.Caller == nil || !run.Caller.Same(by) {
		run.Command = ""
	}
	run.Caller = nil

	return run, err
}
