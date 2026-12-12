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

// Package tracing opens the spans of the server, and sends them to an OTLP
// endpoint. No span has an argument, a command line, an output or the text of
// an error, because each can have a secret in it.
package tracing

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// name is the service of the spans, and the tracer that makes them.
const name = "osapi-mcp"

// flushTimeout is how long the last spans get when the server stops.
var flushTimeout = 5 * time.Second

// Config is where the spans go. The keys have the names of osapi.
type Config struct {
	// OTLPEndpoint is the gRPC endpoint, such as localhost:4317. Empty sends
	// no span.
	OTLPEndpoint string    `mapstructure:"otlp_endpoint"`
	TLS          TLSConfig `mapstructure:"tls"`
}

// TLSConfig is the connection to the endpoint.
type TLSConfig struct {
	// Enabled connects with TLS, and checks the certificate against the
	// roots of this machine.
	Enabled bool `mapstructure:"enabled"`
}

// Init sends the spans of the process to the endpoint of cfg. The function
// that it returns sends the last spans: call it when the process ends.
func Init(
	ctx context.Context,
	cfg Config,
	version string,
	logger *slog.Logger,
) (func(), error) {
	if cfg.OTLPEndpoint == "" {
		return func() {}, nil
	}

	opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(cfg.OTLPEndpoint)}
	if !cfg.TLS.Enabled {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}
	exporter, err := otlptracegrpc.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("telemetry.tracing.otlp_endpoint: %w", err)
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewSchemaless(
			semconv.ServiceName(name),
			semconv.ServiceVersion(version),
		)),
	)
	otel.SetTracerProvider(provider)

	return func() {
		// ctx ended. The last spans get their own time.
		flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
		defer cancel()
		if err := provider.Shutdown(flush); err != nil {
			logger.Warn("the last spans were not sent", "error", err)
		}
	}, nil
}
