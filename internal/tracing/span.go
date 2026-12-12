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

package tracing

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Root opens the span of a call of a tool, which starts a trace. It does not
// continue the trace of the client, because a client can write anything in
// its trace state.
func Root(
	ctx context.Context,
	span string,
) (context.Context, trace.Span) {
	//nolint:spancheck // returns the span to its caller
	return otel.Tracer(name).
		Start(ctx, span, trace.WithNewRoot(), trace.WithSpanKind(trace.SpanKindServer))
}

// Start opens a span in the trace of ctx. Outside a trace it opens none, such
// as for the command that names the caller of each request: a trace for each
// would hide the traces of the tools.
func Start(
	ctx context.Context,
	span string,
	attrs ...attribute.KeyValue,
) (context.Context, trace.Span) {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return ctx, trace.SpanFromContext(ctx)
	}

	//nolint:spancheck // returns the span to its caller
	return otel.Tracer(name).Start(ctx, span, trace.WithAttributes(attrs...))
}

// End ends a span. With an error, the span has the error status and the type
// of the innermost error. The text of the error is in the audit line, which
// has the ID of the trace.
func End(
	span trace.Span,
	err error,
) {
	if err != nil {
		for next := errors.Unwrap(err); next != nil; next = errors.Unwrap(err) {
			err = next
		}
		span.SetStatus(codes.Error, "")
		span.SetAttributes(attribute.String("error.type", fmt.Sprintf("%T", err)))
	}
	span.End()
}

// ID returns the ID of the trace of ctx, or "" outside a trace.
func ID(
	ctx context.Context,
) string {
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		return sc.TraceID().String()
	}

	return ""
}
