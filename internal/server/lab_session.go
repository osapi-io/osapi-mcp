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
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/osapi-io/osapi-mcp/internal/lab"
)

// The actions of lab_session.
const (
	actionTake     = "take"
	actionGiveBack = "give_back"
)

// LabSessionInput takes or gives back the lock of the lab.
type LabSessionInput struct {
	Action string `json:"action" jsonschema:"take or give_back"`
	Name   string `json:"name"   jsonschema:"the name of the session, such as the issue that you work on: osapi-1139"`
}

func (s *Server) addLabSession(
	srv *mcp.Server,
) error {
	return addActingTool(s, srv, &mcp.Tool{
		Name: "lab_session",
		Description: "Take the lock of the lab for a session, or give it back. Take it before bump and int, and " +
			"give it back when you finish, also when a step fails: each other agent waits for it. It does not " +
			"wait: it refuses while a different session or run holds the lab, and tells which. A session " +
			"that started no run for 2 hours is stale, and the next one takes the lab from it.",
	}, s.labSession)
}

func (s *Server) labSession(
	ctx context.Context,
	in LabSessionInput,
) (lab.Lock, error) {
	switch in.Action {
	case actionTake:
		return s.Lab.TakeSession(ctx, in.Name)
	case actionGiveBack:
		return s.Lab.GiveBackSession(ctx, in.Name)
	default:
		return lab.Lock{}, fmt.Errorf(
			"%q is not an action: use %s or %s",
			in.Action,
			actionTake,
			actionGiveBack,
		)
	}
}
