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

package cmd_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/cmd"
	"github.com/osapi-io/osapi-mcp/cmd/mocks"
	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/feedback"
	"github.com/osapi-io/osapi-mcp/internal/github"
	"github.com/osapi-io/osapi-mcp/internal/lab"
	"github.com/osapi-io/osapi-mcp/internal/server"
	"github.com/osapi-io/osapi-mcp/internal/tailnet"
)

type ServePublicTestSuite struct {
	suite.Suite
}

func TestServePublicTestSuite(t *testing.T) {
	suite.Run(t, new(ServePublicTestSuite))
}

// tailnetAddr is the tailnet address of this machine in each test.
var tailnetAddr = netip.MustParseAddr("100.64.0.1")

// failListener fails each Accept, as a listener that its socket lost does.
type failListener struct {
	net.Listener
}

func (failListener) Accept() (net.Conn, error) {
	return nil, errors.New("socket closed")
}

// tailnetListener gives each connection the addresses of one that a peer of
// the tailnet made.
type tailnetListener struct {
	net.Listener
}

func (l tailnetListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()

	return tailnetConn{conn}, err
}

type tailnetConn struct {
	net.Conn
}

func (tailnetConn) LocalAddr() net.Addr {
	return net.TCPAddrFromAddrPort(netip.AddrPortFrom(tailnetAddr, 8765))
}

func (tailnetConn) RemoteAddr() net.Addr {
	return net.TCPAddrFromAddrPort(netip.MustParseAddrPort("100.64.0.2:51000"))
}

// initialize sends the first request of a client to addr, with host as its
// Host, and returns the status of the answer.
func initialize(
	addr string,
	host string,
) (int, error) {
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",` +
		`"capabilities":{},"clientInfo":{"name":"test","version":"test"}}}`
	req, err := http.NewRequest(
		http.MethodPost,
		"http://"+addr+server.Path,
		strings.NewReader(body),
	)
	if err != nil {
		return 0, err
	}
	req.Host = host
	// A connection that stays open makes the server wait when it stops.
	req.Close = true
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}

	return resp.StatusCode, resp.Body.Close()
}

func (s *ServePublicTestSuite) TestServe() {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	// served ends when the row that calls the server has its answers.
	served, stop := context.WithCancel(context.Background())
	defer stop()
	answers := map[string]int{}
	// first is the listener that the row of a failed second listen opened.
	var first net.Listener

	tests := []struct {
		name string
		// lab makes the lab dir of the row in dir.
		lab     func(dir string) error
		ctx     context.Context
		args    func(dir string) []string
		addrs   []netip.Addr
		addrErr error
		// listen is how the server listens: on a free port of loopback,
		// or as the row breaks it.
		listen   func(address string) (net.Listener, error)
		getwd    func() (string, error)
		wantAddr []string
		wantLog  []string
		wantErr  string
		// check, when set, runs after the command.
		check func()
	}{
		{
			name:     "it listens on each tailnet address and on loopback, until its context ends",
			ctx:      canceled,
			args:     func(dir string) []string { return []string{"--lab-dir", dir} },
			addrs:    []netip.Addr{tailnetAddr},
			wantAddr: []string{"100.64.0.1:8765", "127.0.0.1:8765"},
			wantLog:  []string{"osapi-mcp listens", "/mcp"},
		},
		{
			name: "a peer reaches it by the tailnet name of the machine, and not by a name of a web page",
			ctx:  served,
			args: func(dir string) []string { return []string{"--lab-dir", dir} },
			listen: func(string) (net.Listener, error) {
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					return nil, err
				}
				go func() {
					defer stop()
					for _, host := range []string{"laptop.example.ts.net:8765", "page.example.com:8765"} {
						code, err := initialize(ln.Addr().String(), host)
						s.NoError(err)
						answers[host] = code
					}
				}()

				return tailnetListener{ln}, nil
			},
			wantAddr: []string{"127.0.0.1:8765"},
			check: func() {
				s.Equal(map[string]int{
					"laptop.example.ts.net:8765": http.StatusOK,
					"page.example.com:8765":      http.StatusForbidden,
				}, answers)
			},
		},
		{
			name: "a lab dir from the working directory, and paths that are absolute",
			ctx:  canceled,
			args: func(dir string) []string {
				return []string{"--audit", filepath.Join(dir, "audit.log"), "--port", "9000"}
			},
			getwd:    func() (string, error) { return "/work", nil },
			wantAddr: []string{"127.0.0.1:9000"},
			wantLog:  []string{"lab=/work"},
		},
		{
			name:    "a working directory that cannot be read",
			args:    func(string) []string { return []string{"--lab-dir", "lab"} },
			getwd:   func() (string, error) { return "", errors.New("no such directory") },
			wantErr: "lab dir: no such directory",
		},
		{
			name:    "a config that is not valid",
			args:    func(string) []string { return []string{"--port", "0"} },
			wantErr: "server.port 0 is not from 1 to 65535",
		},
		{
			name:    "an audit log whose directory cannot be made",
			lab:     func(dir string) error { return os.WriteFile(filepath.Join(dir, ".lab"), nil, 0o600) },
			args:    func(dir string) []string { return []string{"--lab-dir", dir} },
			wantErr: "audit log: mkdir <dir>/.lab: not a directory",
		},
		{
			name:    "an audit log that cannot be opened",
			lab:     func(dir string) error { return os.MkdirAll(filepath.Join(dir, ".lab/mcp/audit.log"), 0o700) },
			args:    func(dir string) []string { return []string{"--lab-dir", dir} },
			wantErr: "audit log: open <dir>/.lab/mcp/audit.log: is a directory",
		},
		{
			name: "an endpoint of the spans that is not an address",
			args: func(dir string) []string {
				return []string{"--lab-dir", dir, "--otlp-endpoint", "%zz"}
			},
			wantErr: "telemetry.tracing.otlp_endpoint: parse",
		},
		{
			name:    "a tailnet that does not answer",
			args:    func(dir string) []string { return []string{"--lab-dir", dir} },
			addrErr: errors.New("tailscale addresses: connection refused"),
			wantErr: "tailscale addresses: connection refused",
		},
		{
			name:    "an address that cannot listen",
			args:    func(dir string) []string { return []string{"--lab-dir", dir} },
			listen:  func(string) (net.Listener, error) { return nil, errors.New("address in use") },
			wantErr: "listen: address in use",
		},
		{
			name:  "a second address that cannot listen closes the first",
			args:  func(dir string) []string { return []string{"--lab-dir", dir} },
			addrs: []netip.Addr{tailnetAddr},
			listen: func(address string) (net.Listener, error) {
				if address == "127.0.0.1:8765" {
					return nil, errors.New("address in use")
				}
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				first = ln

				return ln, err
			},
			wantErr: "listen: address in use",
			check: func() {
				_, err := first.Accept()
				s.ErrorIs(err, net.ErrClosed)
			},
		},
		{
			name: "a listener that fails",
			ctx:  context.Background(),
			args: func(dir string) []string { return []string{"--lab-dir", dir} },
			listen: func(string) (net.Listener, error) {
				ln, err := net.Listen("tcp", "127.0.0.1:0")

				return failListener{ln}, err
			},
			wantErr: "serve: socket closed",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			dir := s.T().TempDir()
			if tt.lab != nil {
				s.Require().NoError(tt.lab(dir))
			}
			ts := mocks.NewMockTailnet(gomock.NewController(s.T()))
			ts.EXPECT().
				Self(gomock.Any()).
				Return(tailnet.Self{Name: "laptop.example.ts.net", Addrs: tt.addrs}, tt.addrErr).
				MaxTimes(1)
			ts.EXPECT().WhoIs(gomock.Any(), gomock.Any()).Return(caller.Caller{}, nil).AnyTimes()
			defer cmd.SetTailnet(ts)()
			var mu sync.Mutex
			var addrs []string
			listen := tt.listen
			if listen == nil {
				listen = func(string) (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }
			}
			defer cmd.SetListen(func(_ string, address string) (net.Listener, error) {
				mu.Lock()
				addrs = append(addrs, address)
				mu.Unlock()

				return listen(address)
			})()
			if tt.getwd != nil {
				defer cmd.SetGetwd(tt.getwd)()
			}
			ctx := tt.ctx
			if ctx == nil {
				ctx = canceled
			}

			var out, errOut syncBuffer
			code := cmd.Execute(ctx, append([]string{"serve"}, tt.args(dir)...), nil, &out, &errOut)
			if tt.check != nil {
				tt.check()
			}

			if tt.wantErr != "" {
				s.Equal(1, code)
				s.Contains(errOut.String(), "error: "+strings.ReplaceAll(tt.wantErr, "<dir>", dir))

				return
			}
			s.Zero(code)
			s.Equal(tt.wantAddr, addrs)
			for _, want := range tt.wantLog {
				s.Contains(errOut.String(), want)
			}
		})
	}
}

func (s *ServePublicTestSuite) TestNewServer() {
	acting := []caller.Rule{{Node: "laptop", Login: "alice@example.com"}}
	owners := []caller.Rule{{Node: "phone", Login: "alice@example.com"}}
	addrs := []netip.Addr{netip.MustParseAddr("100.64.0.1")}

	tests := []struct {
		name       string
		callers    cmd.CallersConfig
		wantActing []caller.Rule
		wantOwners []caller.Rule
	}{
		{name: "a config with no list permits no caller of the tailnet"},
		{
			name:       "each list of the config goes to the server as it is",
			callers:    cmd.CallersConfig{Acting: acting, Owners: owners},
			wantActing: acting,
			wantOwners: owners,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			srv := cmd.NewServer(
				cmd.Config{
					Lab:      cmd.LabConfig{HubState: "state"},
					GitHub:   cmd.GitHubConfig{Owner: "example"},
					Feedback: cmd.FileConfig{Path: "notes"},
					Callers:  tt.callers,
				},
				func(path string) string { return filepath.Join("/lab", path) },
				memfs.New(),
				io.Discard,
				mocks.NewMockTailnet(gomock.NewController(s.T())),
				tailnet.Self{Name: "driver.example.ts.net", Addrs: addrs},
				slog.New(slog.NewTextHandler(io.Discard, nil)),
			)

			s.Equal(tt.wantActing, srv.Acting)
			s.Equal(tt.wantOwners, srv.Owners)
			s.Equal("driver.example.ts.net", srv.Name)
			s.Equal(addrs, srv.Addrs)
			checkout, ok := srv.Lab.(*lab.Lab)
			s.Require().True(ok)
			s.Equal([]string{"/lab", "state"}, []string{checkout.Dir, checkout.HubState})
			notes, ok := srv.Feedback.(*feedback.Store)
			s.Require().True(ok)
			s.Equal("/lab/notes", notes.Path)
			gh, ok := srv.GitHub.(github.GitHub)
			s.Require().True(ok)
			s.Equal("example", gh.Owner)
		})
	}
}

func (s *ServePublicTestSuite) TestNewTailnet() {
	tests := []struct {
		name string
	}{
		{name: "the default is the local API of Tailscale of this machine"},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.IsType(&tailnet.Local{}, cmd.NewTailnet())
		})
	}
}
