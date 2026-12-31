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
// API of Tailscale or the OS, and each call of a tool writes one line of
// audit.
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
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/lab"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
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
	// Name is the name of this machine in the DNS of the tailnet, which a
	// client can use as the host of the URL.
	Name string
	// Local names a caller on loopback: a process of this machine, such as
	// an agent that runs beside the server.
	Local Identifier
	// Acting names the callers of the tailnet that may use a tool that changes
	// the lab. A process of this machine may always use one.
	Acting []caller.Rule
	// Owners names the callers of the tailnet that may approve a request. With
	// none, nobody can make a request.
	Owners []caller.Rule
	// Addrs are the tailnet addresses of this machine. A request from one of
	// them comes from a process of this machine, which is never an owner.
	Addrs []netip.Addr
	// Feedback keeps what the agents say would help them.
	Feedback Feedback
	Audit    *audit.Log
	Logger   *slog.Logger
	// Version is the version of the server, as MCP clients see it.
	Version string
	// Now is the clock of the audit and of the times that a tool reads.
	Now func() time.Time

	// arguments has the arguments of each tool. Handler fills it before a
	// request comes.
	arguments map[string][]argument
}

// argument is one argument of a tool.
type argument struct {
	name string
	// text is true for free text, such as a note, which the audit line does
	// not have. The field of the input has the tag `audit:"text"`.
	text bool
}

// Handler returns the HTTP handler of the server: MCP over streamable
// HTTP, for each caller that the tailnet or the OS names. It fails when the
// input of a tool has no schema.
func (s *Server) Handler() (http.Handler, error) {
	srv := mcp.NewServer(&mcp.Implementation{Name: Name, Version: s.Version}, &mcp.ServerOptions{
		Instructions: instructions,
		Logger:       s.Logger,
	})
	srv.AddReceivingMiddleware(s.auditCalls)
	s.arguments = map[string][]argument{}
	for _, add := range []func(*mcp.Server) error{
		s.addLabStatus,
		s.addIntSummary,
		s.addDenials,
		s.addPRStatus,
		s.addFeedback,
		s.addFeedbackList,
		s.addLabSession,
		s.addBump,
		s.addInt,
		s.addRunStatus,
		s.addVMExec,
		s.addTeardown,
		s.addApprove,
	} {
		if err := add(srv); err != nil {
			return nil, err
		}
	}

	mcpHandler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Logger: s.Logger},
	)

	mux := http.NewServeMux()
	mux.Handle(Path, s.checkHost(s.identify(mcpHandler)))

	return mux, nil
}

// ShutdownTimeout is how long the calls that run get to end after the
// context of Start ends.
const ShutdownTimeout = 10 * time.Second

// Start serves the MCP server on each listener until ctx ends, then gives
// the calls that run ShutdownTimeout to end, and closes the listeners. A
// listener that fails ends Start with its error. When Handler fails, Start
// closes the listeners and serves nothing.
func (s *Server) Start(
	ctx context.Context,
	listeners []net.Listener,
) error {
	handler, err := s.Handler()
	if err != nil {
		for _, ln := range listeners {
			_ = ln.Close()
		}

		return err
	}
	httpServer := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}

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
	`To test a build, take the lab with lab_session, start bump and then int, read each with run_status ` +
	`and int_summary, and give the lab back with lab_session. ` +
	`vm_exec runs one command on a VM, with no root. ` +
	`When a workflow of the lab is slow, or you run commands for want of a tool, record it with feedback: ` +
	`the owner reads feedback_list to decide the next tools. ` +
	`teardown only records a request, which runs after an owner of the lab approves it. ` +
	`No tool changes the sudo rules of the lab, or takes a setting of its firewall from you: a person ` +
	`changes those.`

// checkHost refuses a request whose Host is not an address, localhost or the
// name of this machine. A web page can point a name of its own at an address
// of this server. The browser then lets the page call the tools as the
// machine that it runs on. The Host of such a request is the name of the page.
func (s *Server) checkHost(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.isOwnHost(r.Host) {
			s.Logger.Warn("refused a request with the host of a different machine",
				"addr", r.RemoteAddr, "host", r.Host)
			http.Error(
				w,
				"the host of the URL is not an address or the tailnet name of the lab server",
				http.StatusForbidden,
			)

			return
		}
		next.ServeHTTP(w, r)
	})
}

// isOwnHost reports whether host, with or without a port, is an address,
// localhost, or the name of this machine, in full or without the tailnet.
func (s *Server) isOwnHost(
	host string,
) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return true
	}
	short, _, _ := strings.Cut(s.Name, ".")
	for _, own := range []string{"localhost", s.Name, short} {
		if own != "" && strings.EqualFold(host, own) {
			return true
		}
	}

	return false
}

// identify names the caller of each request: through the OS for a request
// on loopback, and through Tailscale for each other request. It refuses a
// request whose caller it cannot name.
func (s *Server) identify(
	next http.Handler,
) http.Handler {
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
		data, _ := json.Marshal(c)
		r.Header.Set(callerHeader, string(data))
		next.ServeHTTP(w, r)
	})
}

// isLoopback reports whether remoteAddr, an ip:port, is on loopback.
func isLoopback(
	remoteAddr string,
) bool {
	addr, err := netip.ParseAddrPort(remoteAddr)

	return err == nil && addr.Addr().Unmap().IsLoopback()
}

// handler is the body of a tool: its typed input, its typed output.
type handler[In, Out any] func(ctx context.Context, in In) (Out, error)

// namePattern is the shape of an argument that names a thing, such as a VM, a
// repository, a path or a time. The audit line has each of these, so a
// sentence or a command does not match: it has a space or a quote.
const namePattern = `^[A-Za-z0-9._/:+-]{0,200}$`

// forType makes the input schema of a tool from the type of its input.
var forType = jsonschema.ForType

// addTool adds a tool that runs h. An argument that is a string and not free
// text must have the shape of a name.
func addTool[In, Out any](
	s *Server,
	srv *mcp.Server,
	tool *mcp.Tool,
	h handler[In, Out],
) error {
	schema, err := forType(reflect.TypeFor[In](), nil)
	if err != nil {
		return fmt.Errorf("the input of tool %s: %w", tool.Name, err)
	}
	s.arguments[tool.Name] = []argument{}
	for _, field := range reflect.VisibleFields(reflect.TypeFor[In]()) {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		arg := argument{name: name, text: field.Tag.Get("audit") == "text"}
		s.arguments[tool.Name] = append(s.arguments[tool.Name], arg)
		value := schema.Properties[name]
		if value.Items != nil {
			value = value.Items
		}
		if value.Type == "string" && !arg.text {
			value.Pattern = namePattern
		}
	}
	tool.InputSchema = schema
	mcp.AddTool(srv, tool, func(
		ctx context.Context,
		req *mcp.CallToolRequest,
		in In,
	) (*mcp.CallToolResult, Out, error) {
		c := callFrom(ctx)
		var out Out
		var err error
		// A call whose arguments the server cannot read is refused.
		c.input, c.withheld, err = s.accepted(req.Params)
		if err == nil {
			c.ran = true
			out, err = h(ctx, in)
		}

		return nil, out, err
	})

	return nil
}

// mayAct refuses a caller that may not use a tool that changes the lab. A
// process of this machine may, and a caller that Acting names.
func (s *Server) mayAct(
	c caller.Caller,
) error {
	if c.LocalUser != "" ||
		slices.ContainsFunc(s.Acting, func(r caller.Rule) bool { return r.Match(c) }) {
		return nil
	}

	return errNotListed
}

// mayApprove refuses a caller that may not approve a request. Only a caller
// that Owners names may. A process of this machine is never an owner, because
// the agents run here. On loopback it has no node, so no rule names it. One
// that calls a tailnet address of this machine has one of Addrs.
func (s *Server) mayApprove(
	c caller.Caller,
) error {
	addr, err := netip.ParseAddrPort(c.Addr)
	if err != nil || slices.Contains(s.Addrs, addr.Addr().Unmap()) ||
		!slices.ContainsFunc(s.Owners, func(r caller.Rule) bool { return r.Match(c) }) {
		return errNotOwner
	}

	return nil
}

// errNotOwner is the refusal of approve to a caller that is not an owner.
var errNotOwner = errors.New(
	"only a caller of the tailnet that callers.owners of the config lists may approve a request, and no process " +
		"of the machine of the server",
)

// errNotListed is the refusal of an acting tool to a caller that may not act.
var errNotListed = errors.New(
	"this tool changes the lab: only a process of the machine of the server, or a caller that " +
		"callers.acting of its config lists, may use it",
)

// addActingTool adds a tool that changes the lab. It refuses a caller that may
// not act, before the tool does anything. Its audit line is the only
// record of who changed it, so it writes one line before h runs too, with the
// outcome started, and h does not run when that line cannot be written.
func addActingTool[In, Out any](
	s *Server,
	srv *mcp.Server,
	tool *mcp.Tool,
	h handler[In, Out],
) error {
	tool.Description += " It changes the lab, and the audit log names you as the caller. Only a process of the " +
		"machine of the server, or a caller that its config lists, may use it."
	return addGuardedTool(s, srv, tool, s.mayAct, h)
}

// addGuardedTool adds a tool that refuses each caller that permit refuses,
// before it does anything, and writes the line with the outcome started.
func addGuardedTool[In, Out any](
	s *Server,
	srv *mcp.Server,
	tool *mcp.Tool,
	permit func(caller.Caller) error,
	h handler[In, Out],
) error {
	tool.Annotations = &mcp.ToolAnnotations{DestructiveHint: new(true)}

	return addTool(s, srv, tool, func(
		ctx context.Context,
		in In,
	) (Out, error) {
		c := callFrom(ctx)
		if err := permit(c.caller); err != nil {
			var zero Out

			return zero, err
		}
		if err := s.Audit.Write(ctx, audit.Entry{
			Time:     s.Now().UTC(),
			Caller:   c.caller,
			Tool:     tool.Name,
			Input:    c.input,
			Withheld: c.withheld,
			Outcome:  audit.OutcomeStarted,
			TraceID:  tracing.ID(ctx),
		}); err != nil {
			var zero Out

			return zero, err
		}

		return h(ctx, in)
	})
}

// auditEnd returns the function that writes the audit line of the end of a
// run, with the caller and the input of the call that started it.
func (s *Server) auditEnd(
	ctx context.Context,
) func(lab.Run) {
	c := callFrom(ctx)
	// The call ends before the run does.
	ctx = context.WithoutCancel(ctx)

	return func(run lab.Run) {
		entry := audit.Entry{
			Time:     run.Started,
			Caller:   c.caller,
			Tool:     run.Kind,
			Input:    c.input,
			Withheld: c.withheld,
			Record:   run.ID,
			Outcome:  audit.OutcomeOK,
			Duration: run.Ended.Sub(run.Started).String(),
			TraceID:  tracing.ID(ctx),
		}
		if run.Error != "" {
			entry.Outcome, entry.Error = audit.OutcomeError, run.Error
		}
		if err := s.Audit.Write(ctx, entry); err != nil {
			s.Logger.Error("the end of a run has no audit line", "run", run.ID, "error", err)
		}
	}
}

// auditCalls is the middleware that makes one span and writes one line of
// audit for each call of a tool, with the caller, the input and the outcome.
// It is not in the handler of a tool, because a call that the SDK refuses,
// such as one that the input schema does not permit, does not reach that
// handler. A call whose audit line cannot be written fails.
func (s *Server) auditCalls(
	next mcp.MethodHandler,
) mcp.MethodHandler {
	return func(
		ctx context.Context,
		method string,
		req mcp.Request,
	) (mcp.Result, error) {
		toolReq, ok := req.(*mcp.CallToolRequest)
		if !ok {
			return next(ctx, method, req)
		}

		start := s.Now()
		c := &call{caller: callerOf(toolReq)}
		// The name of a tool that the server does not have is not in the span,
		// because the caller made it up.
		spanName := "tool.unknown"
		if _, ok := s.arguments[toolReq.Params.Name]; ok {
			spanName = "tool." + toolReq.Params.Name
		}
		ctx, span := tracing.Root(ctx, spanName)
		res, err := next(context.WithValue(ctx, callKey{}, c), method, req)

		callErr := err
		if result, ok := res.(*mcp.CallToolResult); ok && err == nil {
			callErr = result.GetError()
		}
		entry := audit.Entry{
			Time:     start.UTC(),
			Caller:   c.caller,
			Tool:     toolReq.Params.Name,
			Input:    c.input,
			Withheld: c.withheld,
			Record:   c.record,
			Outcome:  audit.OutcomeOK,
			Duration: s.Now().Sub(start).String(),
			TraceID:  tracing.ID(ctx),
		}
		if callErr != nil {
			entry.Outcome, entry.Error = audit.OutcomeError, callErr.Error()
		}
		var recipeErr *lab.RecipeError
		if errors.As(callErr, &recipeErr) {
			// The caller gets the output of the recipe, and the line does not.
			// Err has only the program and its exit code.
			entry.Error = recipeErr.Err.Error()
		}
		if !c.ran {
			entry.Tool, entry.Input, entry.Error = s.refused(toolReq.Params)
		}
		auditErr := s.Audit.Write(ctx, entry)
		if callErr == nil {
			callErr = auditErr
		}
		tracing.Status(span, callErr)
		span.End()
		if auditErr != nil {
			var failed mcp.CallToolResult
			failed.SetError(fmt.Errorf("%s: %w", toolReq.Params.Name, auditErr))

			return &failed, nil
		}

		return res, err
	}
}

// accepted returns the input for the audit line of a call that reached its
// tool, and the names of the arguments whose text it leaves out. It fails
// for arguments that are not a JSON object.
func (s *Server) accepted(
	params *mcp.CallToolParamsRaw,
) (json.RawMessage, []string, error) {
	values := map[string]json.RawMessage{}
	if len(params.Arguments) > 0 {
		if err := json.Unmarshal(params.Arguments, &values); err != nil {
			return nil, nil, fmt.Errorf("read the arguments: %w", err)
		}
	}
	var withheld []string
	for _, arg := range s.arguments[params.Name] {
		if _, ok := values[arg.name]; ok && arg.text {
			delete(values, arg.name)
			withheld = append(withheld, arg.name)
		}
	}
	// The values came from JSON, so they always marshal.
	data, _ := json.Marshal(values)

	return data, withheld, nil
}

// refusedInput is the input in the audit line of a refused call.
type refusedInput struct {
	// Names are the names of the arguments that the tool has.
	Names []string `json:"names"`
	// Others is the number of the other arguments.
	Others int `json:"others"`
}

// refused returns the tool, the input and the error for the audit line of a
// call that did not reach its tool. Nobody knows what the caller wrote in
// such a call, and it can be a secret: a value, a name that the tool does
// not have, or the error of the SDK, which repeats a value. Thus the line has
// only names that the server knows.
func (s *Server) refused(
	params *mcp.CallToolParamsRaw,
) (string, json.RawMessage, string) {
	known, ok := s.arguments[params.Name]
	if !ok {
		return "", nil, "refused: the server has no such tool"
	}

	const mismatch = "refused: the arguments do not match the input schema"
	var values map[string]json.RawMessage
	if err := json.Unmarshal(params.Arguments, &values); err != nil {
		return params.Name, nil, mismatch
	}
	in := refusedInput{Names: []string{}}
	for _, arg := range known {
		if _, ok := values[arg.name]; ok {
			in.Names = append(in.Names, arg.name)
		}
	}
	in.Others = len(values) - len(in.Names)
	// A refusedInput has only strings and an int, which always marshal.
	data, _ := json.Marshal(in)

	return params.Name, data, mismatch
}

// call is one call of a tool, which auditCalls and the tool share.
type call struct {
	caller caller.Caller
	// ran is true when the call reached its tool.
	ran bool
	// input and withheld are what accepted returns, when the call ran.
	input    json.RawMessage
	withheld []string
	// record names what the tool wrote that has the rest of the call: the
	// note that keeps its text, or the run that it started.
	record string
}

// callKey is the key of the call in the context of a tool.
type callKey struct{}

// callFrom returns the call of the tool whose context ctx is.
func callFrom(
	ctx context.Context,
) *call {
	if c, ok := ctx.Value(callKey{}).(*call); ok {
		return c
	}

	return &call{}
}

// callerOf reads the caller that identify wrote into the request.
func callerOf(
	req *mcp.CallToolRequest,
) caller.Caller {
	var c caller.Caller
	if req.Extra == nil || req.Extra.Header == nil {
		return c
	}
	if err := json.Unmarshal([]byte(req.Extra.Header.Get(callerHeader)), &c); err != nil {
		return caller.Caller{}
	}

	return c
}
