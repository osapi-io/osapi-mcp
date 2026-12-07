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

// Package main is the MCP server of the osapi lab. It listens only on
// loopback and on the tailnet addresses of this machine, and runs beside
// the checkout of osapi-lab that it reads.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/osapi-lab/internal/audit"
	"github.com/osapi-io/osapi-lab/internal/command"
	"github.com/osapi-io/osapi-lab/internal/feedback"
	"github.com/osapi-io/osapi-lab/internal/github"
	"github.com/osapi-io/osapi-lab/internal/lab"
	"github.com/osapi-io/osapi-lab/internal/localpeer"
	"github.com/osapi-io/osapi-lab/internal/server"
	"github.com/osapi-io/osapi-lab/internal/tailnet"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("osapi-lab mcp", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	labDir := flag.String("lab-dir", ".", "the checkout of osapi-lab, with its .lab")
	port := flag.Int(
		"port",
		8765,
		"the port on loopback and on each tailnet address of this machine",
	)
	hubState := flag.String(
		"hub-state",
		".osapi-lab",
		"the state directory of the hub, from the home directory",
	)
	owner := flag.String(
		"github-owner",
		"osapi-io",
		"the owner of the repositories that pr_status reads",
	)
	auditPath := flag.String("audit", ".lab/mcp/audit.log", "the audit log, from the checkout")
	feedbackPath := flag.String(
		"feedback",
		".lab/mcp/feedback.log",
		"the notes of the feedback tool, from the checkout",
	)
	flag.Parse()

	dir, err := filepath.Abs(*labDir)
	if err != nil {
		return fmt.Errorf("lab dir: %w", err)
	}

	fs := osfs.NewWithNoIdm()
	auditFile := filepath.Join(dir, *auditPath)
	if err := fs.MkdirAll(filepath.Dir(auditFile), 0o700); err != nil {
		return fmt.Errorf("audit log: %w", err)
	}
	f, err := fs.OpenFile(auditFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("audit log: %w", err)
	}
	defer func() { _ = f.Close() }()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ts := tailnet.NewLocal()
	addrs, err := ts.Addrs(ctx)
	if err != nil {
		return err
	}

	runner := command.Exec{}
	srv := &server.Server{
		Lab:      &lab.Lab{Dir: dir, FS: fs, Runner: runner, HubState: *hubState},
		GitHub:   github.GitHub{Runner: runner, Owner: *owner},
		Tailnet:  ts,
		Local:    localpeer.Lsof{Runner: runner},
		Feedback: &feedback.Store{FS: fs, Path: filepath.Join(dir, *feedbackPath)},
		Audit:    audit.New(f),
		Logger:   logger,
		Version:  version(),
		Now:      time.Now,
	}
	httpServer := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	// Loopback is for the agents that run on this machine. The tailnet
	// addresses are for each other machine. No other address listens.
	addrs = append(addrs, netip.AddrFrom4([4]byte{127, 0, 0, 1}))
	errs := make(chan error, len(addrs))
	for _, addr := range addrs {
		ln, err := net.Listen("tcp", netip.AddrPortFrom(addr, uint16(*port)).String())
		if err != nil {
			return fmt.Errorf("listen: %w", err)
		}
		logger.Info(
			"osapi-lab mcp listens",
			"url",
			fmt.Sprintf("http://%s%s", ln.Addr(), server.Path),
			"lab",
			dir,
		)
		go func() { errs <- httpServer.Serve(ln) }()
	}

	select {
	case <-ctx.Done():
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve: %w", err)
		}
	}

	// The signal canceled ctx. The shutdown gets its own time to end the
	// calls that run.
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	return httpServer.Shutdown(shutdown)
}

// version is the version of the module of this build.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}

	return "dev"
}
