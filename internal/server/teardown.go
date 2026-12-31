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
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/osapi-io/osapi-mcp/internal/lab"
)

// TeardownInput selects the session that holds the lab.
type TeardownInput struct {
	Session string `json:"session" jsonschema:"the session that holds the lab, from lab_session"`
}

// errNoOwner is the refusal of a request that nobody can approve.
var errNoOwner = errors.New(
	"nobody can approve a request: callers.owners of the config of the server is empty",
)

func (s *Server) addTeardown(
	srv *mcp.Server,
) error {
	return addActingTool(s, srv, &mcp.Tool{
		Name: "teardown",
		Description: "Ask an owner of the lab to remove it from the hub, with each VM, as just teardown does. This " +
			"call only records the request, and gives its ID. Give the ID to an owner: the teardown runs after the " +
			"owner calls approve with it, in the next hour, while your session holds the lab. Read it with " +
			"run_status.",
	}, s.teardown)
}

func (s *Server) teardown(
	ctx context.Context,
	in TeardownInput,
) (lab.Run, error) {
	if len(s.Owners) == 0 {
		return lab.Run{}, errNoOwner
	}
	c := callFrom(ctx)
	run, err := s.Lab.RequestTeardown(ctx, c.caller, in.Session)
	c.record = run.ID
	run.Caller = nil

	return run, err
}
