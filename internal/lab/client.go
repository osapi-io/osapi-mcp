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

package lab

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/osapi-io/osapi-mcp/internal/command"
)

// osapi runs the osapi client of the lab, with the config of the lab, and
// decodes its JSON output into out.
func (l *Lab) osapi(
	ctx context.Context,
	out any,
	args ...string,
) error {
	res, err := l.Runner.Run(ctx, command.Command{
		Name: l.path(".lab", "bin", "osapi"),
		Args: append([]string{"-f", l.path(".lab", "config", "osapi.yaml"), "client"}, args...),
		Dir:  l.Dir,
	})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(res.Stdout, out); err != nil {
		return fmt.Errorf("decode the output of osapi client: %w", err)
	}

	return nil
}

// Agents returns each agent that the controller knows.
func (l *Lab) Agents(
	ctx context.Context,
) ([]Agent, error) {
	var list struct {
		Items []Agent `json:"items"`
	}
	if err := l.osapi(ctx, &list, "agent", "list", "--json"); err != nil {
		return nil, fmt.Errorf("list the agents: %w", err)
	}

	return list.Items, nil
}

// Controller returns the health of the controller.
func (l *Lab) Controller(
	ctx context.Context,
) (Controller, error) {
	var health Controller
	if err := l.osapi(ctx, &health, "health", "status", "--json"); err != nil {
		return Controller{}, fmt.Errorf("read the health of the controller: %w", err)
	}

	return health, nil
}
