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

// ApproveInput selects the request to approve.
type ApproveInput struct {
	RequestID string `json:"request_id" jsonschema:"the ID that teardown gave to the caller that asked"`
}

func (s *Server) addApprove(
	srv *mcp.Server,
) error {
	return addGuardedTool(s, srv, &mcp.Tool{
		Name: "approve",
		Description: "Approve a request of teardown, which then runs one time, in the background. Read the request " +
			"with run_status first: it tells what runs and who asked for it. It changes the lab, and the audit log " +
			"names you as the caller. Only an owner of the lab that the config of the server lists may use this " +
			"tool, from the tailnet, and nobody approves a request of their own. Do not call it as an agent: an " +
			"owner decides.",
	}, s.mayApprove, s.approve)
}

func (s *Server) approve(
	ctx context.Context,
	in ApproveInput,
) (lab.Run, error) {
	c := callFrom(ctx)
	run, err := s.Lab.Approve(ctx, c.caller, in.RequestID, s.auditEnd(ctx))
	c.record = run.ID

	return run, err
}
