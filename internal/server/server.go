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

// Package server is the MCP server of the lab: the tools that read and run
// the lab, over streamable HTTP, for callers on the tailnet and processes of
// this machine on loopback. Each request names its caller, through the local
// API of Tailscale or the OS, and each call of a
// tool writes one line of audit.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/caller"
)

// Name is the name of the server, as MCP clients see it.
const Name = "osapi-mcp"

// Path is the path of the MCP endpoint.
const Path = "/mcp"

// callerHeader carries the caller of a request, as identify names it, from
// the HTTP handler to the tools. The handler deletes the header that a
// client sends, so a caller cannot name itself.
const callerHeader = "X-Osapi-Mcp-Caller"

// Server holds what the tools use.
type Server struct {
	Lab    Lab
	GitHub GitHub
	// Tailnet names a caller from a peer of the tailnet.
	Tailnet Identifier
	// Local names a caller on loopback: a process of this machine, such as
	// an agent that runs beside the server.
	Local Identifier
	// Feedback keeps what the agents say would help them.
	Feedback Feedback
	Audit    *audit.Log
	Logger   *slog.Logger
	// Version is the version of the server, as MCP clients see it.
	Version string
	// Now is the clock of the audit and of the times that a tool reads.
	Now func() time.Time
}

// Handler returns the HTTP handler of the server: MCP over streamable
// HTTP, for each caller that the tailnet or the OS names.
func (s *Server) Handler() http.Handler {
	srv := mcp.NewServer(&mcp.Implementation{Name: Name, Version: s.Version}, &mcp.ServerOptions{
		Instructions: instructions,
		Logger:       s.Logger,
	})
	s.addLabStatus(srv)
	s.addIntSummary(srv)
	s.addDenials(srv)
	s.addPRStatus(srv)
	s.addFeedback(srv)
	s.addFeedbackList(srv)

	mcpHandler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Logger: s.Logger},
	)

	mux := http.NewServeMux()
	mux.Handle(Path, s.identify(mcpHandler))

	return mux
}

// ShutdownTimeout is how long the calls that run get to end after the
// context of Start ends.
const ShutdownTimeout = 10 * time.Second

// Start serves the MCP server on each listener until ctx ends, then gives
// the calls that run ShutdownTimeout to end, and closes the listeners. A
// listener that fails ends Start with its error.
func (s *Server) Start(
	ctx context.Context,
	listeners []net.Listener,
) error {
	httpServer := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}

	errs := make(chan error, len(listeners))
	for _, ln := range listeners {
		s.Logger.Info("osapi-mcp listens", "url", fmt.Sprintf("http://%s%s", ln.Addr(), Path))
		go func() { errs <- httpServer.Serve(ln) }()
	}

	var serveErr error
	select {
	case <-ctx.Done():
	case err := <-errs:
		serveErr = fmt.Errorf("serve: %w", err)
	}

	// ctx ended. The shutdown gets its own time to end the calls that run.
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), ShutdownTimeout)
	defer cancel()

	return errors.Join(serveErr, httpServer.Shutdown(shutdown))
}

// instructions tells a client what the server is for.
const instructions = `The tools of the osapi lab: a hub with the controller of osapi, and VMs ` +
	`with one agent each. lab_status tells who holds the lab and which build runs where. ` +
	`int_summary reads the result of the integration suite, split into new and known failures. ` +
	`denials reads SELinux and AppArmor denials on the VMs. pr_status tells if a pull request ` +
	`of osapi-io can merge: its review labels, the review comments that name its head, and its checks. ` +
	`When a workflow of the lab is slow, or you run commands for want of a tool, record it with feedback: ` +
	`the owner reads feedback_list to decide the next tools. ` +
	`No tool removes the lab or changes its security settings: a person does that.`

// identify names the caller of each request: through the OS for a request
// on loopback, and through Tailscale for each other request. It refuses a
// request whose caller it cannot name.
func (s *Server) identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del(callerHeader)
		who := s.Tailnet
		if isLoopback(r.RemoteAddr) {
			who = s.Local
		}
		c, err := who.WhoIs(r.Context(), r.RemoteAddr)
		if err != nil {
			s.Logger.Warn("refused a request with no caller", "addr", r.RemoteAddr, "error", err)
			http.Error(
				w,
				"the lab answers only peers of its tailnet and processes of its machine",
				http.StatusForbidden,
			)

			return
		}
		// A Caller has only strings and an int, which always marshal.
		data, _ := json.Marshal(c) //nolint:errcheck
		r.Header.Set(callerHeader, string(data))
		next.ServeHTTP(w, r)
	})
}

// isLoopback reports whether remoteAddr, an ip:port, is on loopback.
func isLoopback(remoteAddr string) bool {
	addr, err := netip.ParseAddrPort(remoteAddr)

	return err == nil && addr.Addr().Unmap().IsLoopback()
}

// handler is the body of a tool: its typed input, its typed output.
type handler[In, Out any] func(ctx context.Context, in In) (Out, error)

// addTool adds a tool whose each call writes one line of audit, with the
// caller, the input and the outcome. A call whose audit line cannot be
// written fails.
func addTool[In, Out any](
	s *Server,
	srv *mcp.Server,
	tool *mcp.Tool,
	h handler[In, Out],
) {
	mcp.AddTool(srv, tool, func(
		ctx context.Context,
		req *mcp.CallToolRequest,
		in In,
	) (*mcp.CallToolResult, Out, error) {
		start := s.Now()
		c := callerOf(req)
		out, err := h(context.WithValue(ctx, callerKey{}, c), in)

		entry := audit.Entry{
			Time:     start.UTC(),
			Caller:   c,
			Tool:     tool.Name,
			Input:    req.Params.Arguments,
			Outcome:  audit.OutcomeOK,
			Duration: s.Now().Sub(start).String(),
		}
		if err != nil {
			entry.Outcome, entry.Error = audit.OutcomeError, err.Error()
		}
		if auditErr := s.Audit.Write(entry); auditErr != nil {
			var zero Out

			return nil, zero, fmt.Errorf("%s: %w", tool.Name, auditErr)
		}

		return nil, out, err
	})
}

// callerKey is the key of the caller in the context of a tool.
type callerKey struct{}

// callerFrom returns the caller of the tool whose context ctx is.
func callerFrom(ctx context.Context) caller.Caller {
	c, _ := ctx.Value(callerKey{}).(caller.Caller)

	return c
}

// callerOf reads the caller that identify wrote into the request.
func callerOf(req *mcp.CallToolRequest) caller.Caller {
	var c caller.Caller
	if req.Extra == nil || req.Extra.Header == nil {
		return c
	}
	if err := json.Unmarshal([]byte(req.Extra.Header.Get(callerHeader)), &c); err != nil {
		return caller.Caller{}
	}

	return c
}
