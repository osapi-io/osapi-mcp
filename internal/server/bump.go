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

// BumpInput selects the build and where it goes.
type BumpInput struct {
	Session string   `json:"session"           jsonschema:"the session that holds the lab, from lab_session"`
	Targets []string `json:"targets,omitempty" jsonschema:"nats, controller, ui, jaeger, hub, vms, client or the name of a VM; empty is each one"`
	Osapi   string   `json:"osapi,omitempty"   jsonschema:"the absolute path of the worktree of osapi to build, on the machine of the server; empty is the checkout of the lab"`
}

func (s *Server) addBump(
	srv *mcp.Server,
) error {
	return addActingTool(s, srv, &mcp.Tool{
		Name: "bump",
		Description: "Build osapi and put it into the running processes of the hub and the VMs, with no new " +
			"images, as just bump does. It takes about two minutes, so it runs in the background: read it with " +
			"run_status and the ID that this tool gives. Your session must hold the lab, and one run is in " +
			"progress at a time.",
	}, s.bump)
}

func (s *Server) bump(
	ctx context.Context,
	in BumpInput,
) (lab.Run, error) {
	run, err := s.Lab.Bump(ctx, lab.RunInput{
		Session:  in.Session,
		Targets:  in.Targets,
		Checkout: in.Osapi,
	}, s.auditEnd(ctx))
	callFrom(ctx).record = run.ID

	return run, err
}
