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

package lab_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/command/mocks"
	"github.com/osapi-io/osapi-mcp/internal/lab"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

// labDir is the checkout of osapi-lab in each test.
const labDir = "/lab"

// groupVars has the VMs of a lab in each test.
const groupVars = `---
lab_vms:
  - name: ubuntu-1
    image: ubuntu
  - name: fedora-1
    image: fedora
lab_mode: deploy
`

type LabPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
	fs     *memfs.MemFS
	lab    *lab.Lab
}

func TestLabPublicTestSuite(t *testing.T) {
	suite.Run(t, new(LabPublicTestSuite))
}

func (s *LabPublicTestSuite) SetupSubTest() {
	s.runner, s.fs, s.lab = newLab(s.T())
}

// newLab returns a lab in memory with a mock runner.
func newLab(
	t *testing.T,
) (*mocks.MockRunner, *memfs.MemFS, *lab.Lab) {
	runner := mocks.NewMockRunner(gomock.NewController(t))
	fs := memfs.New()

	return runner, fs, &lab.Lab{Dir: labDir, FS: fs, Runner: runner, HubState: ".osapi-lab"}
}

// call is the call of a tool that a row makes: its context, and its spans.
type call struct {
	ctx      context.Context
	id       trace.SpanID
	recorder *tracetest.SpanRecorder
}

// newCall starts the span of a call, and records the spans under it until the
// row ends.
func newCall(
	t *testing.T,
) *call {
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	ctx, span := tracing.Root(context.Background(), "tool")

	return &call{ctx: ctx, id: span.SpanContext().SpanID(), recorder: recorder}
}

// spans returns the name of each span that ended, the span above it, and if
// it failed. No span has the secret that a row gives to a command.
func (c *call) spans(
	s *suite.Suite,
) []string {
	ended := c.recorder.Ended()
	if len(ended) == 0 {
		return nil
	}
	s.NotContains(fmt.Sprintf("%+v", tracetest.SpanStubsFromReadOnlySpans(ended)), "s3cret")
	names := map[trace.SpanID]string{c.id: "tool"}
	for _, span := range ended {
		names[span.SpanContext().SpanID()] = span.Name()
	}
	out := make([]string, 0, len(ended))
	for _, span := range ended {
		name := span.Name() + " under " + names[span.Parent().SpanID()]
		if span.Status().Code == codes.Error {
			name += " failed"
		}
		out = append(out, name)
	}

	return out
}

// writeFile writes a file of the checkout, and the directories above it.
func writeFile(
	t *testing.T,
	fs *memfs.MemFS,
	name string,
	data string,
) {
	path := filepath.Join(labDir, name)
	if err := fs.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fs.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (s *LabPublicTestSuite) TestVMs() {
	tests := []struct {
		name    string
		vars    string
		want    []string
		wantErr string
	}{
		{
			name: "the VMs of group_vars, in order",
			vars: groupVars,
			want: []string{"ubuntu-1", "fedora-1"},
		},
		{
			name: "a lab with no VMs",
			vars: "lab_mode: deploy\n",
			want: []string{},
		},
		{
			name:    "no group_vars",
			wantErr: "read the VMs of the lab: open /lab/ansible/group_vars/all.yml:",
		},
		{
			name:    "group_vars that is not YAML",
			vars:    "lab_vms: [\n",
			wantErr: "read the VMs of the lab: yaml:",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.vars != "" {
				writeFile(s.T(), s.fs, "ansible/group_vars/all.yml", tt.vars)
			}

			got, err := s.lab.VMs()

			if tt.wantErr != "" {
				s.ErrorContains(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
