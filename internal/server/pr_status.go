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

	"github.com/osapi-io/osapi-mcp/internal/github"
)

// PRStatusInput names a pull request.
type PRStatusInput struct {
	Repo   string `json:"repo"   jsonschema:"the repository, such as osapi or osapi-io/osapi"`
	Number int    `json:"number" jsonschema:"the number of the pull request"`
}

func (s *Server) addPRStatus(
	srv *mcp.Server,
) error {
	return addTool(s, srv, &mcp.Tool{
		Name: "pr_status",
		Description: "Read whether a pull request of osapi-io can merge: its head commit, its state and " +
			"mergeable state, the labels standards-reviewed and code-reviewed, the last comment of each review " +
			"and whether that comment names the current head, and each check of the head with one state: " +
			"success, pending, failure, or none (no check is not green). It reads the REST API through gh. " +
			"It changes nothing.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.prStatus)
}

func (s *Server) prStatus(
	ctx context.Context,
	in PRStatusInput,
) (github.PR, error) {
	return s.GitHub.PR(ctx, in.Repo, in.Number)
}
