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

// Package caller is the identity of the caller of a request to the lab
// server: a peer of the tailnet, or a process of this machine on loopback.
package caller

import "slices"

// Caller is who sent a request.
type Caller struct {
	// Login is the login name of the user that owns a tailnet peer, such as
	// alice@example.com. A tagged peer and a local caller have none.
	Login string `json:"login,omitempty"`
	// Node is the name of a tailnet peer.
	Node string `json:"node,omitempty"`
	// Tags are the ACL tags of a tagged peer.
	Tags []string `json:"tags,omitempty"`
	// LocalUser is the user of the OS that owns the process of a caller on
	// loopback.
	LocalUser string `json:"local_user,omitempty"`
	// PID is the process of a caller on loopback.
	PID int `json:"pid,omitempty"`
	// Command is the name of the process of a caller on loopback.
	Command string `json:"command,omitempty"`
	// Addr is the address and port that the request came from.
	Addr string `json:"addr"`
}

// Same reports whether two requests came from the same caller: the same user
// and node of the tailnet, or the same process of this machine. The port of
// Addr is different in each connection, so it does not count. A caller with no
// node and no user is nobody's.
func (c Caller) Same(
	other Caller,
) bool {
	return (c.Node != "" || c.LocalUser != "") &&
		c.Login == other.Login &&
		c.Node == other.Node &&
		slices.Equal(c.Tags, other.Tags) &&
		c.LocalUser == other.LocalUser &&
		c.PID == other.PID &&
		c.Command == other.Command
}
