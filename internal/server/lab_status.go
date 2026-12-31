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

// LabStatusInput is the input of lab_status: it has none.
type LabStatusInput struct{}

// LabStatusOutput is the state of the lab. A part that the server could not
// read is absent, and Errors says why.
type LabStatusOutput struct {
	Lock       lab.Lock        `json:"lock"                 jsonschema:"who holds the lock of the hub, and since when"`
	Controller *lab.Controller `json:"controller,omitempty" jsonschema:"the health and the build of the controller of the hub"`
	Agents     []lab.Agent     `json:"agents"               jsonschema:"each agent that the controller knows, with its state and its build"`
	Builds     []lab.Build     `json:"builds"               jsonschema:"the last build of osapi in the checkout of the lab, for each OS"`
	Errors     []string        `json:"errors,omitempty"     jsonschema:"each part of the lab that the server could not read, and why"`
}

func (s *Server) addLabStatus(
	srv *mcp.Server,
) error {
	return addTool(s, srv, &mcp.Tool{
		Name: "lab_status",
		Description: "Read the state of the lab: who holds its lock (a session such as osapi-1139, or one run) and " +
			"since when, the build of the controller, each agent with its state and build, and the last build " +
			"of osapi in the checkout. Read it before you take the lab or test a build. It changes nothing.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.labStatus)
}

// labStatus reads each part of the lab, and keeps the parts that it could
// read when an other part fails.
func (s *Server) labStatus(
	ctx context.Context,
	_ LabStatusInput,
) (LabStatusOutput, error) {
	out := LabStatusOutput{Agents: []lab.Agent{}, Builds: []lab.Build{}}

	lock, err := s.Lab.Lock(ctx)
	if err != nil {
		out.Errors = append(out.Errors, err.Error())
	}
	out.Lock = lock

	if controller, err := s.Lab.Controller(ctx); err != nil {
		out.Errors = append(out.Errors, err.Error())
	} else {
		out.Controller = &controller
	}

	if agents, err := s.Lab.Agents(ctx); err != nil {
		out.Errors = append(out.Errors, err.Error())
	} else if agents != nil {
		out.Agents = agents
	}

	if builds, err := s.Lab.Builds(); err != nil {
		out.Errors = append(out.Errors, err.Error())
	} else if builds != nil {
		out.Builds = builds
	}

	return out, nil
}
