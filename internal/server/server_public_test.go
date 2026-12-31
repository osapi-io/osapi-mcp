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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/suite"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/github"
	"github.com/osapi-io/osapi-mcp/internal/lab"
	"github.com/osapi-io/osapi-mcp/internal/server"
	"github.com/osapi-io/osapi-mcp/internal/server/mocks"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

// now is the clock of each test.
var now = time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)

// alice is the caller of each test: an agent on this machine, on loopback.
var alice = caller.Caller{LocalUser: "alice", PID: 4242, Command: "claude", Addr: "127.0.0.1:1"}

// peer is a caller from the tailnet.
var peer = caller.Caller{Login: "alice@example.com", Node: "laptop", Addr: "100.64.0.2:51000"}

// owner is a caller from the tailnet that may approve a request.
var owner = caller.Caller{Login: "alice@example.com", Node: "phone", Addr: "100.64.0.9:51000"}

// auditWriter is an io.Writer that a test reads after the server wrote to
// it from the goroutine of a request.
type auditWriter struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	fail bool
}

func (w *auditWriter) Write(
	p []byte,
) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fail {
		return 0, errors.New("disk full")
	}

	return w.buf.Write(p)
}

// text returns what the server wrote to the audit log.
func (w *auditWriter) text() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.buf.String()
}

// entries returns the audit entries that the server wrote.
func (w *auditWriter) entries() []audit.Entry {
	var out []audit.Entry
	for line := range strings.Lines(w.text()) {
		var e audit.Entry
		if err := json.Unmarshal([]byte(line), &e); err == nil {
			out = append(out, e)
		}
	}

	return out
}

// serverSuite starts the server over HTTP with mocks, and a client of it.
type serverSuite struct {
	suite.Suite

	lab      *mocks.MockLab
	gh       *mocks.MockGitHub
	feedback *mocks.MockFeedback
	tailnet  *mocks.MockIdentifier
	local    *mocks.MockIdentifier
	audit    *auditWriter
	logs     *bytes.Buffer
	// who is the caller that the server names. A row can make it a peer.
	who     caller.Caller
	server  *server.Server
	http    *httptest.Server
	session *mcp.ClientSession
}

func (s *serverSuite) SetupSubTest() {
	s.start(false)
}

func (s *serverSuite) TearDownSubTest() {
	s.stop()
}

// reporter ends the test binary at an unexpected call of a mock. The call is
// in a goroutine of the server, where FailNow of testing.T ends only the
// goroutine, and the client then waits for an answer that never comes.
type reporter struct {
	*testing.T
}

func (r reporter) Fatalf(
	format string,
	args ...any,
) {
	panic(fmt.Sprintf(format, args...))
}

// start starts the server and connects a client, with an audit log that
// fails each write when failAudit is true.
func (s *serverSuite) start(
	failAudit bool,
) {
	ctrl := gomock.NewController(reporter{s.T()})
	s.lab = mocks.NewMockLab(ctrl)
	s.gh = mocks.NewMockGitHub(ctrl)
	s.feedback = mocks.NewMockFeedback(ctrl)
	s.tailnet = mocks.NewMockIdentifier(ctrl)
	s.local = mocks.NewMockIdentifier(ctrl)
	s.who = alice
	s.local.EXPECT().WhoIs(gomock.Any(), gomock.Any()).AnyTimes().
		DoAndReturn(func(context.Context, string) (caller.Caller, error) { return s.who, nil })
	s.audit = &auditWriter{fail: failAudit}
	otel.SetTracerProvider(noop.NewTracerProvider())
	s.logs = &bytes.Buffer{}

	srv := &server.Server{
		Lab:      s.lab,
		GitHub:   s.gh,
		Feedback: s.feedback,
		Tailnet:  s.tailnet,
		Local:    s.local,
		Acting:   []caller.Rule{{Node: "desktop", Login: "alice@example.com"}},
		Owners:   []caller.Rule{{Node: "phone", Login: "alice@example.com"}},
		Addrs:    []netip.Addr{netip.MustParseAddr("100.64.0.1")},
		Audit:    audit.New(s.audit),
		Logger: slog.New(
			slog.NewTextHandler(s.logs, &slog.HandlerOptions{Level: slog.LevelError}),
		),
		Version: "test",
		Now:     func() time.Time { return now },
	}
	s.server = srv
	handler, err := srv.Handler()
	s.Require().NoError(err)
	s.http = httptest.NewServer(handler)

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   s.http.URL + server.Path,
		MaxRetries: -1,
	}, nil)
	s.Require().NoError(err)
	s.session = session
}

func (s *serverSuite) stop() {
	_ = s.session.Close()
	s.http.Close()
}

// call calls a tool, and returns its result and its structured output as
// JSON.
func (s *serverSuite) call(
	name string,
	args any,
) (*mcp.CallToolResult, string) {
	res, err := s.session.CallTool(
		context.Background(),
		&mcp.CallToolParams{Name: name, Arguments: args},
	)
	s.Require().NoError(err)
	out, err := json.Marshal(res.StructuredContent)
	s.Require().NoError(err)

	return res, string(out)
}

// setFail makes each next write to the log fail, or not.
func (w *auditWriter) setFail(
	fail bool,
) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.fail = fail
}

// line is an audit line of alice, on the clock of the tests.
func line(
	tool string,
	input string,
	outcome string,
	errText string,
) audit.Entry {
	e := audit.Entry{
		Time: now, Caller: alice, Tool: tool, Input: json.RawMessage(input),
		Outcome: outcome, Error: errText, Duration: "0s",
	}
	if outcome == audit.OutcomeStarted {
		e.Duration = ""
	}

	return e
}

// text returns the text of a result, such as the message of an error.
func text(
	res *mcp.CallToolResult,
) string {
	var parts []string
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, t.Text)
		}
	}

	return strings.Join(parts, "\n")
}

// jsonOf returns v as JSON.
func (s *serverSuite) jsonOf(
	v any,
) string {
	data, err := json.Marshal(v)
	s.Require().NoError(err)

	return string(data)
}

type ServerPublicTestSuite struct {
	serverSuite
}

func TestServerPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ServerPublicTestSuite))
}

func (s *ServerPublicTestSuite) TestHandler() {
	tests := []struct {
		name  string
		check func()
	}{
		{
			name: "it lists each tool, and what each one does to the lab",
			check: func() {
				res, err := s.session.ListTools(context.Background(), nil)
				s.Require().NoError(err)
				// A tool only reads, or adds a note and destroys nothing, or
				// changes the lab and says so.
				kinds := map[string]string{}
				for _, t := range res.Tools {
					switch {
					case t.Annotations.ReadOnlyHint:
						kinds[t.Name] = "reads"
					case *t.Annotations.DestructiveHint:
						kinds[t.Name] = "changes the lab"
						s.Contains(t.Description, "It changes the lab, and the audit log names you")
					default:
						kinds[t.Name] = "adds a note"
					}
				}
				s.Equal(map[string]string{
					"lab_status":    "reads",
					"int_summary":   "reads",
					"denials":       "reads",
					"pr_status":     "reads",
					"feedback":      "adds a note",
					"feedback_list": "reads",
					"lab_session":   "changes the lab",
					"bump":          "changes the lab",
					"int":           "changes the lab",
					"run_status":    "reads",
					"vm_exec":       "changes the lab",
					"teardown":      "changes the lab",
					"approve":       "changes the lab",
				}, kinds)
			},
		},
		{
			name: "a peer of the tailnet is named by Tailscale",
			check: func() {
				s.tailnet.EXPECT().WhoIs(gomock.Any(), peer.Addr).Return(peer, nil)

				rec := s.post(peer.Addr, "100.64.0.1:8765")

				s.Equal(http.StatusOK, rec.Code)
			},
		},
		{
			name: "a host that is an address, localhost or the name of the machine is served",
			check: func() {
				s.tailnet.EXPECT().WhoIs(gomock.Any(), peer.Addr).Return(peer, nil).AnyTimes()
				want, got := map[string]int{}, map[string]int{}
				for _, host := range []string{
					"100.64.0.1", "[fd7a:115c:a1e0::1]:8765", "[fd7a:115c:a1e0::1]", "localhost:8765",
					"driver.example.ts.net:8765", "Driver.Example.ts.net", "driver:8765",
				} {
					want[host], got[host] = http.StatusOK, s.post(peer.Addr, host).Code
				}
				s.Equal(want, got)
			},
		},
		{
			name: "a host that a web page can point at the server is refused before its caller is named",
			check: func() {
				// The mock of the tailnet expects no call.
				want, got := map[string]string{}, map[string]string{}
				for _, host := range []string{
					"page.example.com:8765", "page.example.com", "driver.example.ts.net.example.com:8765",
					"100.64.0.1.example.com", "driver.example.com", "",
					"xdriver.example.ts.net:8765", "page.localhost:8765",
				} {
					rec := s.post(peer.Addr, host)
					s.Equal(http.StatusForbidden, rec.Code)
					want[host] = "the host of the URL is not an address or the tailnet name of the lab server\n"
					got[host] = rec.Body.String()
				}
				s.Equal(want, got)
			},
		},
		{
			name: "a host that a web page can point at the server does not get to a tool that changes the lab",
			check: func() {
				desktop := caller.Caller{
					Login: "alice@example.com",
					Node:  "desktop",
					Addr:  "100.64.0.3:51000",
				}
				// The config permits this caller, and its session is open.
				// Thus only the check of the host can refuse the call.
				take := func(host string) int {
					req := httptest.NewRequest(http.MethodPost, server.Path, strings.NewReader(
						`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"lab_session",`+
							`"arguments":{"action":"take","name":"osapi-1139"}}}`,
					))
					req = req.WithContext(context.WithValue(
						req.Context(),
						http.LocalAddrContextKey,
						net.TCPAddrFromAddrPort(netip.MustParseAddrPort("100.64.0.1:8765")),
					))
					req.RemoteAddr, req.Host = desktop.Addr, host
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("Accept", "application/json, text/event-stream")
					req.Header.Set("Mcp-Session-Id", s.session.ID())
					rec := httptest.NewRecorder()
					s.http.Config.Handler.ServeHTTP(rec, req)

					return rec.Code
				}

				// The mocks of the lab and of the tailnet expect no call yet.
				s.Equal(http.StatusForbidden, take("page.example.com:8765"))
				s.Empty(s.audit.entries())

				s.tailnet.EXPECT().WhoIs(gomock.Any(), desktop.Addr).Return(desktop, nil)
				s.lab.EXPECT().TakeSession(gomock.Any(), "osapi-1139").Return(lab.Lock{}, nil)
				s.Equal(http.StatusOK, take("100.64.0.1:8765"))
				lines := s.audit.entries()
				s.Require().Len(lines, 2)
				s.Equal(audit.OutcomeStarted, lines[0].Outcome)
				s.Equal(audit.OutcomeOK, lines[1].Outcome)
			},
		},
		{
			name: "a machine with no tailnet name has no name to serve",
			check: func() {
				srv := &server.Server{
					Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
					Now:    time.Now,
				}
				req := httptest.NewRequest(http.MethodPost, server.Path, strings.NewReader("{}"))
				req.Host = ""
				rec := httptest.NewRecorder()

				handler, err := srv.Handler()
				s.Require().NoError(err)
				handler.ServeHTTP(rec, req)

				s.Equal(http.StatusForbidden, rec.Code)
			},
		},
		{
			name: "an address that is not a peer of the tailnet is refused",
			check: func() {
				s.tailnet.EXPECT().
					WhoIs(gomock.Any(), "192.0.2.1:51000").
					Return(caller.Caller{}, errors.New("no match"))

				rec := s.post("192.0.2.1:51000", "100.64.0.1:8765")

				s.Equal(http.StatusForbidden, rec.Code)
				s.Equal(
					"the lab answers only peers of its tailnet and processes of its machine\n",
					rec.Body.String(),
				)
			},
		},
		{
			name: "a caller on loopback that the OS cannot name is refused",
			check: func() {
				local := mocks.NewMockIdentifier(gomock.NewController(s.T()))
				local.EXPECT().
					WhoIs(gomock.Any(), "[::1]:51000").
					Return(caller.Caller{}, errors.New("no process"))
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, server.Path, strings.NewReader("{}"))
				req.RemoteAddr = "[::1]:51000"
				req.Host = "localhost:8765"
				srv := &server.Server{
					Local:  local,
					Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
					Now:    time.Now,
				}

				handler, err := srv.Handler()
				s.Require().NoError(err)
				handler.ServeHTTP(rec, req)

				s.Equal(http.StatusForbidden, rec.Code)
			},
		},
		{
			name: "the caller in the audit is the one that Tailscale names, not one that the client sends",
			check: func() {
				s.lab.EXPECT().IntSummary("", nil, nil).Return(lab0(), nil)
				spoof := &http.Client{Transport: headerTransport{
					header: "X-Osapi-Mcp-Caller",
					value:  `{"login":"mallory@example.com"}`,
				}}
				client := mcp.NewClient(&mcp.Implementation{Name: "spoof", Version: "test"}, nil)
				session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
					Endpoint: s.http.URL + server.Path, HTTPClient: spoof, MaxRetries: -1,
				}, nil)
				s.Require().NoError(err)
				defer func() { _ = session.Close() }()

				_, err = session.CallTool(
					context.Background(),
					&mcp.CallToolParams{Name: "int_summary", Arguments: map[string]any{}},
				)
				s.Require().NoError(err)

				s.Equal([]audit.Entry{{
					Time: now, Caller: alice, Tool: "int_summary", Input: json.RawMessage(`{}`),
					Outcome: audit.OutcomeOK, Duration: "0s",
				}}, s.audit.entries())
			},
		},
		{
			name:  "each tool that changes the lab refuses a peer that the config does not list",
			check: s.refusesPeer,
		},
		{
			name: "a tool that changes the lab runs for a peer that the config lists",
			check: func() {
				s.who = caller.Caller{
					Node:  "desktop",
					Login: "alice@example.com",
					Addr:  "100.64.0.4:51000",
				}
				s.lab.EXPECT().
					TakeSession(gomock.Any(), "osapi-1139").
					Return(lab.Lock{Held: true}, nil)

				res, _ := s.call(
					"lab_session",
					map[string]any{"action": "take", "name": "osapi-1139"},
				)

				s.False(res.IsError)
			},
		},
		{
			name: "a tool that changes the lab does not run when its line cannot be written",
			check: func() {
				s.stop()
				s.start(true)

				// The mock of the lab expects no call.
				res, _ := s.call("bump", map[string]any{"session": "osapi-1139"})

				s.True(res.IsError)
				s.Equal("bump: write audit entry: disk full", text(res))
			},
		},
		{
			name: "a call with no required property has the names of its arguments in its line",
			check: func() {
				s.refused(
					"feedback", `{"workflow":"s3cret"}`, `missing properties: ["wish"]`,
					"feedback", `{"names":["workflow"],"others":0}`, mismatch,
				)
			},
		},
		{
			name: "a call with properties that the tool does not have counts them in its line",
			check: func() {
				s.refused(
					"feedback", `{"wish":"w","workflow":"w","token":"s3cret","s3cret":1}`,
					"unexpected additional properties",
					"feedback", `{"names":["workflow","wish"],"others":2}`, mismatch,
				)
			},
		},
		{
			name: "a call with a property of the wrong type has no value in its line",
			check: func() {
				s.refused(
					"pr_status", `{"repo":"osapi","number":"s3cret"}`, "s3cret",
					"pr_status", `{"names":["repo","number"],"others":0}`, mismatch,
				)
			},
		},
		{
			name: "a call with a command in place of a name has no value in its line",
			check: func() {
				s.refused(
					"denials",
					`{"vms":["curl -H token:s3cret"]}`,
					"does not match regular expression",
					"denials",
					`{"names":["vms"],"others":0}`,
					mismatch,
				)
			},
		},
		{
			name: "a call with a sentence in place of a name has no value in its line",
			check: func() {
				s.refused(
					"pr_status",
					`{"repo":"the token is s3cret","number":1}`,
					"does not match regular expression",
					"pr_status",
					`{"names":["repo","number"],"others":0}`,
					mismatch,
				)
			},
		},
		{
			name: "a call with a name of 201 characters has no value in its line",
			check: func() {
				s.refused(
					"denials",
					`{"vms":["`+strings.Repeat("a", 201)+`"]}`,
					"does not match regular expression",
					"denials",
					`{"names":["vms"],"others":0}`,
					mismatch,
				)
			},
		},
		{
			name: "a call whose arguments are not an object has no input in its line",
			check: func() {
				s.refused("feedback", `"s3cret"`, "validating", "feedback", "", mismatch)
			},
		},
		{
			name: "a call of a tool that the server does not have has no name and no input in its line",
			check: func() {
				s.refused(
					"s3cret", `{"password":"s3cret"}`, `unknown tool "s3cret"`,
					"", "", "refused: the server has no such tool",
				)
			},
		},
		{
			name: "a call has one span, and the audit line has the ID of its trace",
			check: func() {
				spans := s.record()
				s.lab.EXPECT().Denials(gomock.Any(), gomock.Any(), gomock.Any()).
					DoAndReturn(func(ctx context.Context, _ []string, _ time.Time) ([]lab.VMDenials, error) {
						_, span := tracing.Start(ctx, "exec ssh")
						span.End()

						return nil, nil
					})

				s.call("denials", map[string]any{"vms": []string{"ubuntu-1"}})

				got := spans.Ended()
				s.Require().Len(got, 3)
				call := got[2].SpanContext()
				s.Equal([]string{
					"exec ssh under " + call.SpanID().String(),
					"audit.write under " + call.SpanID().String(),
					"tool.denials under " + trace.SpanID{}.String(),
				}, []string{under(got[0]), under(got[1]), under(got[2])})
				s.Equal(codes.Unset, got[2].Status().Code)
				s.Require().Len(s.audit.entries(), 1)
				s.Equal(call.TraceID().String(), s.audit.entries()[0].TraceID)
			},
		},
		{
			name: "the three audit lines of a run have the trace of its call, also after the call",
			check: func() {
				spans := s.record()
				var ended func(lab.Run)
				s.lab.EXPECT().Bump(gomock.Any(), gomock.Any(), gomock.Any()).
					DoAndReturn(func(_ context.Context, _ lab.RunInput, f func(lab.Run)) (lab.Run, error) {
						ended = f

						return lab.Run{ID: "bump-1", Kind: "bump"}, nil
					})

				s.call("bump", map[string]any{"session": "osapi-1139"})
				ended(lab.Run{ID: "bump-1", Kind: "bump", Started: now, Ended: &now})

				names := make([]string, 0, 4)
				for _, span := range spans.Ended() {
					names = append(names, span.Name())
				}
				s.Equal([]string{"audit.write", "audit.write", "tool.bump", "audit.write"}, names)
				id := spans.Ended()[2].SpanContext().TraceID().String()
				ids := make([]string, 0, 3)
				for _, e := range s.audit.entries() {
					ids = append(ids, e.TraceID)
				}
				s.Equal([]string{id, id, id}, ids)
			},
		},
		{
			name: "no span has a secret that the caller wrote or that an error repeats",
			check: func() {
				spans := s.record()
				s.feedback.EXPECT().
					Add(gomock.Any(), gomock.Any()).
					Return(errors.New("write s3cret"))
				s.gh.EXPECT().
					PR(gomock.Any(), "s3cret", 1).
					Return(github.PR{}, errors.New("no s3cret"))

				s.call("feedback", map[string]any{"workflow": "s3cret", "wish": "s3cret"})
				s.call("pr_status", map[string]any{"repo": "s3cret", "number": 1})
				s.call("pr_status", map[string]any{"repo": "s3cret", "number": "s3cret"})
				_, err := s.session.CallTool(context.Background(), &mcp.CallToolParams{
					Name: "s3cret", Arguments: map[string]any{"s3cret": "s3cret"},
				})
				s.Error(err)

				var failed []string
				for _, span := range spans.Ended() {
					if span.Status().Code == codes.Error {
						failed = append(failed, span.Name())
					}
				}
				s.Equal(
					[]string{"tool.feedback", "tool.pr_status", "tool.pr_status", "tool.unknown"},
					failed,
				)
				s.NotContains(
					fmt.Sprintf("%+v", tracetest.SpanStubsFromReadOnlySpans(spans.Ended())),
					"s3cret",
				)
			},
		},
		{
			name: "a call whose audit line cannot be written has a failed span",
			check: func() {
				s.stop()
				s.start(true)
				spans := s.record()
				s.lab.EXPECT().IntSummary("", nil, nil).Return(lab0(), nil)

				s.call("int_summary", map[string]any{})

				got := spans.Ended()
				s.Require().Len(got, 2)
				s.Equal([]codes.Code{codes.Error, codes.Error}, []codes.Code{
					got[0].Status().Code, got[1].Status().Code,
				})
			},
		},
		{
			name: "a call whose audit line cannot be written fails",
			check: func() {
				s.stop()
				s.start(true)
				s.lab.EXPECT().IntSummary("", nil, nil).Return(lab0(), nil)

				res, _ := s.call("int_summary", map[string]any{})

				s.True(res.IsError)
				s.Equal("int_summary: write audit entry: disk full", text(res))
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, tt.check)
	}
}

// refusesPeer calls each tool that does not only read, as a peer that the
// config does not list. A new tool fails here until it is in one of the two
// lists, so nobody can add a tool that acts and forget the check.
func (s *ServerPublicTestSuite) refusesPeer() {
	// These tools are open to each caller: they change nothing in the lab.
	open := []string{
		"lab_status",
		"int_summary",
		"denials",
		"pr_status",
		"feedback",
		"feedback_list",
		"run_status",
	}
	// These tools act. The arguments are ones that the tool accepts, so only
	// the check of the caller can refuse the call.
	acting := map[string]string{
		"lab_session": `{"action":"take","name":"osapi-1139"}`,
		"bump":        `{"session":"osapi-1139"}`,
		"int":         `{"session":"osapi-1139"}`,
		"vm_exec":     `{"vm":"ubuntu-1","command":"id"}`,
		"teardown":    `{"session":"osapi-1139"}`,
		"approve":     `{"request_id":"teardown-1"}`,
	}
	const refusal = "this tool changes the lab: only a process of the machine of the server, or a caller " +
		"that callers.acting of its config lists, may use it"
	// The mock answers, so a tool with no check fails the row at once.
	s.lab.EXPECT().TakeSession(gomock.Any(), gomock.Any()).AnyTimes()
	s.lab.EXPECT().Bump(gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes()
	s.lab.EXPECT().Int(gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes()
	s.lab.EXPECT().Exec(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes()
	s.lab.EXPECT().RequestTeardown(gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes()
	s.lab.EXPECT().Approve(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes()
	s.who = peer
	tools, err := s.session.ListTools(context.Background(), nil)
	s.Require().NoError(err)

	names, want := make([]string, 0, len(tools.Tools)), []audit.Entry{}
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if slices.Contains(open, tool.Name) {
			continue
		}
		wantErr := refusal
		if tool.Name == "approve" {
			wantErr = notOwner
		}
		res, _ := s.call(tool.Name, json.RawMessage(acting[tool.Name]))
		s.True(res.IsError)
		s.Equal(wantErr, text(res))
		line := audit.Entry{
			Time: now, Caller: peer, Tool: tool.Name, Input: json.RawMessage(acting[tool.Name]),
			Outcome: audit.OutcomeError, Error: wantErr, Duration: "0s",
		}
		if tool.Name == "vm_exec" {
			line.Input, line.Withheld = json.RawMessage(`{"vm":"ubuntu-1"}`), []string{"command"}
		}
		want = append(want, line)
	}
	s.ElementsMatch(append(slices.Collect(maps.Keys(acting)), open...), names)
	// One line for each, and none with the outcome started.
	s.Equal(want, s.audit.entries())
}

// record makes the server record its spans until the row ends.
func (s *ServerPublicTestSuite) record() *tracetest.SpanRecorder {
	spans := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	s.T().Cleanup(func() { otel.SetTracerProvider(previous) })

	return spans
}

// under tells the name of a span and the ID of the span above it.
func under(
	span sdktrace.ReadOnlySpan,
) string {
	return span.Name() + " under " + span.Parent().SpanID().String()
}

// mismatch is the error in the audit line of a call that the input schema
// does not permit.
const mismatch = "refused: the arguments do not match the input schema"

// refused calls a tool with arguments that the server refuses. It expects
// the caller to get wantErr, and one audit line with the tool, the input and
// the error of the line. No part of the line has the secret of the call.
func (s *ServerPublicTestSuite) refused(
	tool string,
	args string,
	wantErr string,
	lineTool string,
	lineInput string,
	lineErr string,
) {
	res, err := s.session.CallTool(
		context.Background(),
		&mcp.CallToolParams{Name: tool, Arguments: json.RawMessage(args)},
	)
	if err == nil {
		s.True(res.IsError)
		err = errors.New(text(res))
	}
	s.ErrorContains(err, wantErr)

	want := audit.Entry{
		Time: now, Caller: alice, Tool: lineTool,
		Outcome: audit.OutcomeError, Error: lineErr, Duration: "0s",
	}
	if lineInput != "" {
		want.Input = json.RawMessage(lineInput)
	}
	s.Equal([]audit.Entry{want}, s.audit.entries())
	s.NotContains(s.audit.text(), "s3cret")
}

// post sends an initialize request from remoteAddr to the tailnet address of
// the server, with host as its Host, and returns the answer.
func (s *serverSuite) post(
	remoteAddr string,
	host string,
) *httptest.ResponseRecorder {
	srv := &server.Server{
		Lab:      s.lab,
		GitHub:   s.gh,
		Feedback: s.feedback,
		Tailnet:  s.tailnet,
		Local:    s.local,
		Audit:    audit.New(s.audit),
		Logger: slog.New(
			slog.NewTextHandler(io.Discard, nil),
		),
		Version: "test",
		Name:    "driver.example.ts.net",
		Now:     func() time.Time { return now },
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",` +
		`"capabilities":{},"clientInfo":{"name":"test","version":"test"}}}`
	req := httptest.NewRequest(http.MethodPost, server.Path, strings.NewReader(body))
	req = req.WithContext(context.WithValue(
		req.Context(),
		http.LocalAddrContextKey,
		net.TCPAddrFromAddrPort(netip.MustParseAddrPort("100.64.0.1:8765")),
	))
	req.RemoteAddr, req.Host = remoteAddr, host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	handler, err := srv.Handler()
	s.Require().NoError(err)
	handler.ServeHTTP(rec, req)

	return rec
}

// headerTransport adds a header to each request.
type headerTransport struct {
	header string
	value  string
}

func (t headerTransport) RoundTrip(
	req *http.Request,
) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set(t.header, t.value)

	return http.DefaultTransport.RoundTrip(req)
}

// failListener fails each Accept, as a listener that its socket lost does.
type failListener struct {
	net.Listener
}

func (failListener) Accept() (net.Conn, error) {
	return nil, errors.New("socket closed")
}

func (s *ServerPublicTestSuite) TestStart() {
	tests := []struct {
		name string
		// listeners returns the listeners of the row, opened.
		listeners func() []net.Listener
		// stop ends ctx after the server answers, when set.
		stop bool
		// schemaErr is the error of the schema of the input of each tool.
		schemaErr error
		wantErr   string
		wantLog   []string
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
		{
			name: "a tool whose input has no schema closes each listener and serves nothing",
			listeners: func() []net.Listener {
				return []net.Listener{s.listen()}
			},
			schemaErr: errors.New("chan int has no schema"),
			wantErr:   "the input of tool lab_status: chan int has no schema",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.schemaErr != nil {
				s.T().Cleanup(server.SetForType(
					func(reflect.Type, *jsonschema.ForOptions) (*jsonschema.Schema, error) {
						return nil, tt.schemaErr
					},
				))
			}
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
				s.Error(err)
			}
		})
	}
}

func (s *ServerPublicTestSuite) TestAccepted() {
	tests := []struct {
		name    string
		args    string
		want    string
		wantErr string
	}{
		{name: "a call with no arguments", want: `{}`},
		{name: "a call with arguments", args: `{"vm":"ubuntu-1"}`, want: `{"vm":"ubuntu-1"}`},
		{
			name:    "arguments that are not an object",
			args:    `[1]`,
			wantErr: "read the arguments: json: cannot unmarshal array into Go value of type map[string]jsontext.Value",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			got, withheld, err := server.Accepted(&server.Server{}, &mcp.CallToolParamsRaw{
				Name:      "lab_status",
				Arguments: json.RawMessage(tt.args),
			})

			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)

				return
			}
			s.Require().NoError(err)
			s.JSONEq(tt.want, string(got))
			s.Nil(withheld)
		})
	}
}

// listen returns a listener on a free port of loopback.
func (s *ServerPublicTestSuite) listen() net.Listener {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	s.Require().NoError(err)

	return ln
}

// answers waits until ln answers HTTP.
func (s *ServerPublicTestSuite) answers(
	ln net.Listener,
) {
	s.Eventually(func() bool {
		resp, err := http.Get("http://" + ln.Addr().String() + "/none")
		if err != nil {
			return false
		}

		return resp.Body.Close() == nil
	}, 5*time.Second, 10*time.Millisecond)
}
