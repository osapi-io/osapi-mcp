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

// Package localpeer names the caller of a request that comes on loopback:
// the process of this machine at the other end of the connection, and the
// user of the OS that owns it.
package localpeer

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/command"
)

// Lsof finds the process at the other end of a loopback connection with
// lsof. macOS has no peer credentials for a TCP socket, so the server asks
// the kernel which process holds the socket of the remote address.
type Lsof struct {
	Runner command.Runner
}

// WhoIs returns the process and the user at remoteAddr, an ip:port on
// loopback. It fails when no process of this machine holds that address.
func (l Lsof) WhoIs(
	ctx context.Context,
	remoteAddr string,
) (caller.Caller, error) {
	_, port, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return caller.Caller{}, fmt.Errorf("local peer %s: %w", remoteAddr, err)
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return caller.Caller{}, fmt.Errorf("local peer %s: %q is not a port", remoteAddr, port)
	}

	res, err := l.Runner.Run(ctx, command.Command{
		Name: "lsof",
		Args: []string{"-nP", "-iTCP:" + port, "-sTCP:ESTABLISHED", "-FpcLn"},
	})
	if err != nil {
		return caller.Caller{}, fmt.Errorf("local peer %s: %w", remoteAddr, err)
	}

	// Each process starts with p, c and L. Then each of its sockets is an n
	// line: local->remote. The socket of the caller has the remote address
	// of the request as its local address.
	var c caller.Caller
	for line := range strings.Lines(string(res.Stdout)) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			continue
		}
		value := line[1:]
		switch line[0] {
		case 'p':
			pid, err := strconv.Atoi(value)
			if err != nil {
				return caller.Caller{}, fmt.Errorf("local peer %s: %w", remoteAddr, err)
			}
			c = caller.Caller{Addr: remoteAddr, PID: pid}
		case 'c':
			c.Command = value
		case 'L':
			c.LocalUser = value
		case 'n':
			if strings.HasPrefix(value, remoteAddr+"->") && c.LocalUser != "" {
				return c, nil
			}
		}
	}

	return caller.Caller{}, fmt.Errorf(
		"local peer %s: no process of this machine holds it",
		remoteAddr,
	)
}
