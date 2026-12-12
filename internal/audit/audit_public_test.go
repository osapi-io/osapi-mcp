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

package audit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

type AuditPublicTestSuite struct {
	suite.Suite
}

func TestAuditPublicTestSuite(t *testing.T) {
	suite.Run(t, new(AuditPublicTestSuite))
}

// failWriter is an io.Writer that fails each write.
type failWriter struct{}

func (failWriter) Write(
	[]byte,
) (int, error) {
	return 0, errors.New("disk full")
}

func (s *AuditPublicTestSuite) TestWrite() {
	at := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		entry   audit.Entry
		fail    bool
		want    string
		wantErr string
	}{
		{
			name: "a call that succeeded, as one line",
			entry: audit.Entry{
				Time: at,
				Caller: caller.Caller{
					Login: "alice@example.com",
					Node:  "laptop",
					Addr:  "100.64.0.2:51000",
				},
				Tool:     "lab_status",
				Input:    json.RawMessage(`{}`),
				Outcome:  audit.OutcomeOK,
				Duration: "1.5s",
			},
			want: `{"time":"2026-12-06T18:00:00Z","caller":{"login":"alice@example.com","node":"laptop","addr":"100.64.0.2:51000"},"tool":"lab_status","input":{},"outcome":"ok","duration":"1.5s"}` + "\n",
		},
		{
			name: "a call that failed keeps its error",
			entry: audit.Entry{
				Time: at,
				Caller: caller.Caller{
					Node: "runner",
					Tags: []string{"tag:ci"},
					Addr: "100.64.0.3:51000",
				},
				Tool:     "denials",
				Outcome:  audit.OutcomeError,
				Error:    "ssh exited 255",
				Duration: "2s",
			},
			want: `{"time":"2026-12-06T18:00:00Z","caller":{"node":"runner","tags":["tag:ci"],"addr":"100.64.0.3:51000"},"tool":"denials","outcome":"error","error":"ssh exited 255","duration":"2s"}` + "\n",
		},
		{
			name:    "an input that is not JSON",
			entry:   audit.Entry{Input: json.RawMessage(`{`)},
			wantErr: "audit entry: json: error calling MarshalJSON",
		},
		{
			name:    "a write that fails",
			entry:   audit.Entry{Time: at},
			fail:    true,
			wantErr: "write audit entry: disk full",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var buf bytes.Buffer
			log := audit.New(&buf)
			if tt.fail {
				log = audit.New(failWriter{})
			}

			spans := tracetest.NewSpanRecorder()
			previous := otel.GetTracerProvider()
			otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
			defer otel.SetTracerProvider(previous)
			ctx, _ := tracing.Root(context.Background(), "tool.denials")

			err := log.Write(ctx, tt.entry)

			s.Require().Len(spans.Ended(), 1)
			s.Equal("audit.write", spans.Ended()[0].Name())
			s.Equal(tt.wantErr != "", spans.Ended()[0].Status().Code == codes.Error)
			if tt.wantErr != "" {
				s.ErrorContains(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, buf.String())
		})
	}
}
