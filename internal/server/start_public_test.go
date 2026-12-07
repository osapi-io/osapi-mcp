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

package server_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/internal/server"
)

type StartPublicTestSuite struct {
	suite.Suite
}

func TestStartPublicTestSuite(t *testing.T) {
	suite.Run(t, new(StartPublicTestSuite))
}

// failListener fails each Accept, as a listener that its socket lost does.
type failListener struct {
	net.Listener
}

func (failListener) Accept() (net.Conn, error) {
	return nil, errors.New("socket closed")
}

func (s *StartPublicTestSuite) TestStart() {
	tests := []struct {
		name string
		// listeners returns the listeners of the row, opened.
		listeners func() []net.Listener
		// stop ends ctx after the server answers, when set.
		stop    bool
		wantErr string
		wantLog []string
	}{
		{
			name: "each listener serves until ctx ends, then each closes",
			listeners: func() []net.Listener {
				return []net.Listener{s.listen(), s.listen()}
			},
			stop:    true,
			wantLog: []string{`msg="osapi-mcp listens"`, "/mcp"},
		},
		{
			name: "a listener that fails ends Start with its error",
			listeners: func() []net.Listener {
				return []net.Listener{s.listen(), failListener{Listener: s.listen()}}
			},
			wantErr: "serve: socket closed",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var logs bytes.Buffer
			srv := &server.Server{
				Logger: slog.New(slog.NewTextHandler(&logs, nil)),
				Now:    time.Now,
			}
			listeners := tt.listeners()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			done := make(chan error, 1)
			go func() { done <- srv.Start(ctx, listeners) }()
			if tt.stop {
				for _, ln := range listeners {
					s.answers(ln)
				}
				cancel()
			}

			select {
			case err := <-done:
				if tt.wantErr != "" {
					s.EqualError(err, tt.wantErr)
				} else {
					s.NoError(err)
				}
			case <-time.After(5 * time.Second):
				s.Fail("Start did not end")
			}
			for _, want := range tt.wantLog {
				s.Contains(logs.String(), want)
			}
			for _, ln := range listeners {
				_, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
				s.Error(err, "the listener closes")
			}
		})
	}
}

// listen returns a listener on a free port of loopback.
func (s *StartPublicTestSuite) listen() net.Listener {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	s.Require().NoError(err)

	return ln
}

// answers waits until ln answers HTTP.
func (s *StartPublicTestSuite) answers(ln net.Listener) {
	s.Eventually(func() bool {
		resp, err := http.Get("http://" + ln.Addr().String() + "/none")
		if err != nil {
			return false
		}

		return resp.Body.Close() == nil
	}, 5*time.Second, 10*time.Millisecond)
}
