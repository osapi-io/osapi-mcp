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

package tailnet_test

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/tailnet"
)

type LocalPublicTestSuite struct {
	suite.Suite

	ctrl *gomock.Controller
	api  *tailnet.MocklocalAPI
}

func TestLocalPublicTestSuite(t *testing.T) {
	suite.Run(t, new(LocalPublicTestSuite))
}

func (s *LocalPublicTestSuite) SetupSubTest() {
	s.ctrl = gomock.NewController(s.T())
	s.api = tailnet.NewMocklocalAPI(s.ctrl)
}

func (s *LocalPublicTestSuite) TestWhoIs() {
	const addr = "100.64.0.2:51000"

	tests := []struct {
		name    string
		resp    *apitype.WhoIsResponse
		err     error
		want    caller.Caller
		wantErr string
	}{
		{
			name: "a peer of a user",
			resp: &apitype.WhoIsResponse{
				Node:        &tailcfg.Node{ComputedName: "laptop"},
				UserProfile: &tailcfg.UserProfile{LoginName: "alice@example.com"},
			},
			want: caller.Caller{Login: "alice@example.com", Node: "laptop", Addr: addr},
		},
		{
			name: "a tagged peer has no login",
			resp: &apitype.WhoIsResponse{
				Node:        &tailcfg.Node{ComputedName: "runner", Tags: []string{"tag:ci"}},
				UserProfile: &tailcfg.UserProfile{LoginName: "tagged-devices"},
			},
			want: caller.Caller{Node: "runner", Tags: []string{"tag:ci"}, Addr: addr},
		},
		{
			name: "a peer with no user profile",
			resp: &apitype.WhoIsResponse{Node: &tailcfg.Node{ComputedName: "laptop"}},
			want: caller.Caller{Node: "laptop", Addr: addr},
		},
		{
			name:    "an answer with no node",
			resp:    &apitype.WhoIsResponse{},
			wantErr: "whois 100.64.0.2:51000: no node",
		},
		{
			name:    "an address that is not a peer",
			err:     errors.New("no match for IP:port"),
			wantErr: "whois 100.64.0.2:51000: no match for IP:port",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.api.EXPECT().WhoIs(gomock.Any(), addr).Return(tt.resp, tt.err)

			got, err := tailnet.NewLocalWithAPI(s.api).WhoIs(context.Background(), addr)

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}

func (s *LocalPublicTestSuite) TestSelf() {
	v4 := netip.MustParseAddr("100.64.0.1")
	v6 := netip.MustParseAddr("fd7a:115c:a1e0::1")

	tests := []struct {
		name    string
		status  *ipnstate.Status
		err     error
		want    tailnet.Self
		wantErr string
	}{
		{
			name: "the name and the addresses of this machine",
			status: &ipnstate.Status{
				Self: &ipnstate.PeerStatus{
					DNSName: "laptop.example.ts.net.", TailscaleIPs: []netip.Addr{v4, v6},
				},
			},
			want: tailnet.Self{Name: "laptop.example.ts.net", Addrs: []netip.Addr{v4, v6}},
		},
		{
			name: "a tailnet with no DNS",
			status: &ipnstate.Status{
				Self: &ipnstate.PeerStatus{TailscaleIPs: []netip.Addr{v4}},
			},
			want: tailnet.Self{Addrs: []netip.Addr{v4}},
		},
		{
			name:    "a machine with no address",
			status:  &ipnstate.Status{Self: &ipnstate.PeerStatus{}},
			wantErr: "tailscale status: this machine has no tailnet address; is Tailscale up?",
		},
		{
			name:    "a status with no self",
			status:  &ipnstate.Status{},
			wantErr: "tailscale status: this machine has no tailnet address; is Tailscale up?",
		},
		{
			name:    "tailscaled does not answer",
			err:     errors.New("connection refused"),
			wantErr: "tailscale status: connection refused",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.api.EXPECT().StatusWithoutPeers(gomock.Any()).Return(tt.status, tt.err)

			got, err := tailnet.NewLocalWithAPI(s.api).Self(context.Background())

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
