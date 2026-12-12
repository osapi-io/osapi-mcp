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

package tracing_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

type TracerPublicTestSuite struct {
	suite.Suite
}

func TestTracerPublicTestSuite(t *testing.T) {
	suite.Run(t, new(TracerPublicTestSuite))
}

func (s *TracerPublicTestSuite) TestInit() {
	tests := []struct {
		name string
		// endpoint is false for a config with no endpoint.
		endpoint bool
		tls      bool
		// bad is an endpoint that is not an address.
		bad string
		// wantFirst is the start of what the endpoint gets: the preface of
		// HTTP/2, or a TLS handshake.
		wantFirst string
		wantLog   string
		wantErr   string
	}{
		{name: "no endpoint sends no span"},
		{
			name:      "an endpoint gets the spans with no TLS",
			endpoint:  true,
			wantFirst: "PRI",
			wantLog:   `level=WARN msg="the last spans were not sent"`,
		},
		{
			name:      "an endpoint with TLS gets a TLS handshake",
			endpoint:  true,
			tls:       true,
			wantFirst: "\x16\x03\x01",
			wantLog:   `level=WARN msg="the last spans were not sent"`,
		},
		{
			name:    "an endpoint that is not an address",
			bad:     "%zz",
			wantErr: `telemetry.tracing.otlp_endpoint: parse "dns:///%zz": invalid URL escape "%zz"`,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			previous := otel.GetTracerProvider()
			defer otel.SetTracerProvider(previous)
			otel.SetTracerProvider(noop.NewTracerProvider())
			defer tracing.SetFlushTimeout(300 * time.Millisecond)()
			addr, first := s.endpoint()
			cfg := tracing.Config{OTLPEndpoint: tt.bad, TLS: tracing.TLSConfig{Enabled: tt.tls}}
			if tt.endpoint {
				cfg.OTLPEndpoint = addr
			}
			var logs bytes.Buffer
			// The context of the server ended when it sends the last spans.
			ctx, cancel := context.WithCancel(context.Background())

			stop, err := tracing.Init(ctx, cfg, "test", slog.New(slog.NewTextHandler(&logs, nil)))

			if tt.wantErr != "" {
				cancel()
				s.EqualError(err, tt.wantErr)

				return
			}
			s.Require().NoError(err)
			_, span := tracing.Root(ctx, "tool.denials")
			s.Equal(tt.endpoint, span.IsRecording())
			span.End()
			cancel()
			stop()
			if tt.wantFirst != "" {
				s.Equal(tt.wantFirst, <-first)
			}
			s.Contains(logs.String(), tt.wantLog)
		})
	}
}

// endpoint listens on a free port of loopback. It gives the first three bytes
// of the first connection, and answers nothing.
func (s *TracerPublicTestSuite) endpoint() (string, <-chan string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	s.Require().NoError(err)
	s.T().Cleanup(func() { _ = ln.Close() })
	first := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		got := make([]byte, 3)
		if _, err := io.ReadFull(conn, got); err != nil {
			return
		}
		first <- string(got)
	}()

	return ln.Addr().String(), first
}
