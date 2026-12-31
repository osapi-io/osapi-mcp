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
	"context"
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

type SpanPublicTestSuite struct {
	suite.Suite

	recorder *tracetest.SpanRecorder
	previous trace.TracerProvider
}

func TestSpanPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SpanPublicTestSuite))
}

func (s *SpanPublicTestSuite) SetupSubTest() {
	s.recorder = tracetest.NewSpanRecorder()
	s.previous = otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(s.recorder)))
}

func (s *SpanPublicTestSuite) TearDownSubTest() {
	otel.SetTracerProvider(s.previous)
}

// client is the trace that a client says it is in.
var client = trace.NewSpanContext(trace.SpanContextConfig{
	TraceID: trace.TraceID{
		1,
	},
	SpanID:     trace.SpanID{1},
	TraceFlags: trace.FlagsSampled,
	Remote:     true,
})

func (s *SpanPublicTestSuite) TestRoot() {
	tests := []struct {
		name string
		ctx  context.Context
	}{
		{name: "a call starts a trace", ctx: context.Background()},
		{
			name: "a call does not continue the trace of a client",
			ctx:  trace.ContextWithRemoteSpanContext(context.Background(), client),
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			_, span := tracing.Root(tt.ctx, "tool.denials")
			span.End()

			s.Require().Len(s.recorder.Ended(), 1)
			got := s.recorder.Ended()[0]
			s.Equal("tool.denials", got.Name())
			s.Equal(trace.SpanKindServer, got.SpanKind())
			s.False(got.Parent().IsValid())
			s.NotEqual(client.TraceID(), got.SpanContext().TraceID())
		})
	}
}

func (s *SpanPublicTestSuite) TestStart() {
	tests := []struct {
		name string
		// root starts a trace first.
		root bool
		want []string
	}{
		{
			name: "a span in a trace is under the span of ctx",
			root: true,
			want: []string{"exec ssh", "tool.denials"},
		},
		{name: "a span outside a trace is none", want: []string{}},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			ctx, root := context.Background(), trace.SpanFromContext(context.Background())
			if tt.root {
				ctx, root = tracing.Root(ctx, "tool.denials")
			}

			_, span := tracing.Start(
				ctx,
				"exec ssh",
				attribute.String("process.executable.name", "ssh"),
			)
			span.End()
			root.End()

			names := make([]string, 0, len(tt.want))
			for _, got := range s.recorder.Ended() {
				names = append(names, got.Name())
			}
			s.Equal(tt.want, names)
			if tt.root {
				child := s.recorder.Ended()[0]
				s.Equal(root.SpanContext().SpanID(), child.Parent().SpanID())
				s.Equal(
					[]attribute.KeyValue{attribute.String("process.executable.name", "ssh")},
					child.Attributes(),
				)
			}
		})
	}
}

func (s *SpanPublicTestSuite) TestStatus() {
	tests := []struct {
		name       string
		err        error
		wantStatus sdktrace.Status
		wantAttrs  []attribute.KeyValue
	}{
		{name: "a call that succeeds has no status"},
		{
			name: "a call that fails has the type of its innermost error, and no text",
			err: fmt.Errorf(
				"read s3cret: %w",
				&fs.PathError{Op: "open", Path: "s3cret", Err: fs.ErrNotExist},
			),
			wantStatus: sdktrace.Status{Code: codes.Error},
			wantAttrs:  []attribute.KeyValue{attribute.String("error.type", "*errors.errorString")},
		},
		{
			name:       "an error with no cause has its own type",
			err:        errors.New("s3cret"),
			wantStatus: sdktrace.Status{Code: codes.Error},
			wantAttrs:  []attribute.KeyValue{attribute.String("error.type", "*errors.errorString")},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			_, span := tracing.Root(context.Background(), "tool.denials")

			tracing.Status(span, tt.err)
			span.End()

			s.Require().Len(s.recorder.Ended(), 1)
			got := s.recorder.Ended()[0]
			s.Equal(tt.wantStatus, got.Status())
			s.Equal(tt.wantAttrs, got.Attributes())
			s.Empty(got.Events())
		})
	}
}

func (s *SpanPublicTestSuite) TestID() {
	tests := []struct {
		name string
		ctx  context.Context
		want string
	}{
		{
			name: "the trace of ctx",
			ctx:  trace.ContextWithSpanContext(context.Background(), client),
			want: "01000000000000000000000000000000",
		},
		{name: "no trace", ctx: context.Background()},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.want, tracing.ID(tt.ctx))
		})
	}
}
