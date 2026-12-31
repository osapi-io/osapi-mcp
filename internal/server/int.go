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

// IntInput selects the suite and where it runs.
type IntInput struct {
	Session string   `json:"session"           jsonschema:"the session that holds the lab, from lab_session"`
	VMs     []string `json:"vms,omitempty"     jsonschema:"the VMs to test; empty is each VM of the lab"`
	Clients []string `json:"clients,omitempty" jsonschema:"the clients to test on each VM, cli or sdk; empty is both on one VM, and one for each VM in turn on two or more"`
	Osapi   string   `json:"osapi,omitempty"   jsonschema:"the absolute path of the worktree of osapi whose suite runs, on the machine of the server; empty is the checkout beside the lab"`
}

func (s *Server) addInt(
	srv *mcp.Server,
) error {
	return addActingTool(s, srv, &mcp.Tool{
		Name: "int",
		Description: "Run osapi's integration suite on the VMs, with its write tests, as just int does. A full " +
			"pass takes about half an hour, so it runs in the background: read it with run_status and int_summary, " +
			"and the ID that this tool gives. Your session must hold the lab, and one run is in progress at a " +
			"time.",
	}, s.int)
}

func (s *Server) int(
	ctx context.Context,
	in IntInput,
) (lab.Run, error) {
	run, err := s.Lab.Int(ctx, lab.RunInput{
		Session:  in.Session,
		Targets:  in.VMs,
		Clients:  in.Clients,
		Checkout: in.Osapi,
	}, s.auditEnd(ctx))
	callFrom(ctx).record = run.ID

	return run, err
}
