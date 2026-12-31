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

// IntSummaryInput selects the run of the integration suite to read.
type IntSummaryInput struct {
	RunID   string   `json:"run_id,omitempty"  jsonschema:"the ID of a run; empty reads the last just int"`
	VMs     []string `json:"vms,omitempty"     jsonschema:"the VMs to read; empty reads each VM of the lab"`
	Clients []string `json:"clients,omitempty" jsonschema:"the clients to read, cli or sdk; empty reads each client that a VM ran"`
}

func (s *Server) addIntSummary(
	srv *mcp.Server,
) error {
	return addTool(s, srv, &mcp.Tool{
		Name: "int_summary",
		Description: "Read the result of osapi's integration suite in the lab, for each VM through each client " +
			"that it ran (cli, sdk or both): pass, fail, incomplete (still running, or stopped) or missing, the time it took, " +
			"and each failed test split into new failures and known failures. A known failure is in " +
			"known-failures.yaml of osapi-lab, with the URL of its issue. A failure with no failed test, such " +
			"as a run that matched no test, has the end of its log. A build error stops the run before a VM " +
			"starts: each client is incomplete, and run_status has the end of the build log. It changes nothing.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.intSummary)
}

func (s *Server) intSummary(
	_ context.Context,
	in IntSummaryInput,
) (lab.IntSummary, error) {
	return s.Lab.IntSummary(in.RunID, in.VMs, in.Clients)
}
