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

package tailnet

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"tailscale.com/client/local"

	"github.com/osapi-io/osapi-mcp/internal/caller"
)

// Local reads the tailnet through the local API of tailscaled on this
// machine.
type Local struct {
	api localAPI
}

// NewLocal returns a Local that talks to the tailscaled of this machine.
func NewLocal() *Local {
	return &Local{api: &local.Client{}}
}

// WhoIs asks tailscaled who the peer at remoteAddr is.
func (l *Local) WhoIs(
	ctx context.Context,
	remoteAddr string,
) (caller.Caller, error) {
	who, err := l.api.WhoIs(ctx, remoteAddr)
	if err != nil {
		return caller.Caller{}, fmt.Errorf("whois %s: %w", remoteAddr, err)
	}
	if who.Node == nil {
		return caller.Caller{}, fmt.Errorf("whois %s: no node", remoteAddr)
	}

	c := caller.Caller{
		Node: who.Node.ComputedName,
		Tags: who.Node.Tags,
		Addr: remoteAddr,
	}
	if !who.Node.IsTagged() && who.UserProfile != nil {
		c.Login = who.UserProfile.LoginName
	}

	return c, nil
}

// Self is this machine, as its tailnet knows it.
type Self struct {
	// Name is the name of the machine in the DNS of the tailnet, such as
	// laptop.example.ts.net. It is empty when the tailnet has no DNS.
	Name string
	// Addrs are the Tailscale addresses of the machine.
	Addrs []netip.Addr
}

// Self returns the name and the Tailscale addresses of this machine.
func (l *Local) Self(
	ctx context.Context,
) (Self, error) {
	st, err := l.api.StatusWithoutPeers(ctx)
	if err != nil {
		return Self{}, fmt.Errorf("tailscale status: %w", err)
	}
	if st.Self == nil || len(st.Self.TailscaleIPs) == 0 {
		return Self{}, errors.New(
			"tailscale status: this machine has no tailnet address; is Tailscale up?",
		)
	}

	return Self{
		Name:  strings.TrimSuffix(st.Self.DNSName, "."),
		Addrs: st.Self.TailscaleIPs,
	}, nil
}
