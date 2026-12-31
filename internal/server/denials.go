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
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/osapi-io/osapi-mcp/internal/lab"
)

const (
	// defaultSince is how far back denials reads when the caller gives no
	// time.
	defaultSince = time.Hour
	// maxSince is how far back denials reads at most.
	maxSince = 7 * 24 * time.Hour
)

// DenialsInput selects the VMs and the time of the denials to read.
type DenialsInput struct {
	VMs   []string `json:"vms,omitempty"   jsonschema:"the VMs to read; empty reads each VM of the lab"`
	Since string   `json:"since,omitempty" jsonschema:"how far back: a duration such as 30m or 2h, or an RFC 3339 time; empty is 1h, and 168h is the most"`
}

// DenialsOutput are the denials of each VM.
type DenialsOutput struct {
	Since time.Time       `json:"since" jsonschema:"the start of the time that the server read"`
	VMs   []lab.VMDenials `json:"vms"   jsonschema:"the denials of each VM, grouped by source, target, class and permissions, the largest group first"`
}

func (s *Server) addDenials(
	srv *mcp.Server,
) error {
	return addTool(s, srv, &mcp.Tool{
		Name: "denials",
		Description: "Read the SELinux AVCs and the AppArmor denials on the VMs of the lab since a time, grouped " +
			"by source (the scontext, or the profile), target (the tcontext, or the path), class and " +
			"permissions, with a count, the first and last time, and the command and name of the last one. " +
			"Use it after a test of a write, to see what the policy of a distribution refused. It changes nothing.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.denials)
}

func (s *Server) denials(
	ctx context.Context,
	in DenialsInput,
) (DenialsOutput, error) {
	since, err := s.since(in.Since)
	if err != nil {
		return DenialsOutput{}, err
	}
	vms, err := s.Lab.Denials(ctx, in.VMs, since)
	if err != nil {
		return DenialsOutput{}, err
	}

	return DenialsOutput{Since: since, VMs: vms}, nil
}

// since reads the start of a time to read: a duration back from now, or a
// time. It refuses a start more than maxSince back, or in the future.
func (s *Server) since(
	value string,
) (time.Time, error) {
	now := s.Now().UTC()
	if value == "" {
		return now.Add(-defaultSince), nil
	}

	start, err := time.Parse(time.RFC3339, value)
	if err != nil {
		d, derr := time.ParseDuration(value)
		if derr != nil {
			return time.Time{}, fmt.Errorf(
				"since %q is not a duration such as 2h, or an RFC 3339 time",
				value,
			)
		}
		start = now.Add(-d)
	}
	if start.After(now) || now.Sub(start) > maxSince {
		return time.Time{}, fmt.Errorf("since %q is not in the last %s", value, maxSince)
	}

	return start.UTC(), nil
}
