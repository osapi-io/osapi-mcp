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

package cmd

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"
	"github.com/spf13/cobra"

	"github.com/osapi-io/osapi-mcp/internal/audit"
	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/feedback"
	"github.com/osapi-io/osapi-mcp/internal/github"
	"github.com/osapi-io/osapi-mcp/internal/lab"
	"github.com/osapi-io/osapi-mcp/internal/localpeer"
	"github.com/osapi-io/osapi-mcp/internal/server"
	"github.com/osapi-io/osapi-mcp/internal/tailnet"
	"github.com/osapi-io/osapi-mcp/internal/tracing"
)

// What serve uses from outside the process. A test replaces them.
var (
	newTailnet = func() Tailnet { return tailnet.NewLocal() }
	listen     = net.Listen
	getwd      = os.Getwd
)

func newServeCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the tools of the lab over MCP",
		Long: "Serve the tools of the osapi lab over streamable HTTP at /mcp, on loopback " +
			"and on the tailnet addresses of this machine. It reads the checkout of " +
			"osapi-lab at lab.dir. A flag sets a key first, then its OSAPI_MCP_ " +
			"environment variable, then the config file, then the default.",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			cfg, err := loadConfig(c.Flags())
			if err != nil {
				return err
			}

			return serve(c.Context(), cfg, newLogger(c.ErrOrStderr(), cfg.Debug))
		},
	}
	addFlags(cmd.Flags())

	return cmd
}

// serve runs the server until ctx ends, then ends the calls that run.
func serve(
	ctx context.Context,
	cfg Config,
	logger *slog.Logger,
) error {
	dir := cfg.Lab.Dir
	if !filepath.IsAbs(dir) {
		wd, err := getwd()
		if err != nil {
			return fmt.Errorf("lab dir: %w", err)
		}
		dir = filepath.Join(wd, dir)
	}
	fromLab := func(path string) string {
		if filepath.IsAbs(path) {
			return path
		}

		return filepath.Join(dir, path)
	}

	fs := osfs.NewWithNoIdm()
	auditFile := fromLab(cfg.Audit.Path)
	if err := fs.MkdirAll(filepath.Dir(auditFile), 0o700); err != nil {
		return fmt.Errorf("audit log: %w", err)
	}
	f, err := fs.OpenFile(auditFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("audit log: %w", err)
	}
	defer func() { _ = f.Close() }()

	stopTracing, err := tracing.Init(ctx, cfg.Telemetry.Tracing, buildVersion().GitVersion, logger)
	if err != nil {
		return err
	}
	defer stopTracing()

	ts := newTailnet()
	self, err := ts.Self(ctx)
	if err != nil {
		return err
	}

	srv := newServer(cfg, fromLab, fs, f, ts, self, logger)
	// Loopback is for the agents that run on this machine. The tailnet
	// addresses are for each other machine. No other address listens.
	addrs := append(self.Addrs, netip.AddrFrom4([4]byte{127, 0, 0, 1}))
	// Each address listens before any serves: when one cannot listen, the
	// others close and none serves.
	listeners := make([]net.Listener, 0, len(addrs))
	for _, addr := range addrs {
		ln, err := listen("tcp", netip.AddrPortFrom(addr, uint16(cfg.Server.Port)).String())
		if err != nil {
			for _, open := range listeners {
				_ = open.Close()
			}

			return fmt.Errorf("listen: %w", err)
		}
		listeners = append(listeners, ln)
	}
	logger.Info("osapi-mcp reads the lab", "lab", dir)

	return srv.Start(ctx, listeners)
}

// newServer returns the server that cfg describes. fromLab makes a path of the
// config absolute, auditLog is the open audit log, and self is this machine.
func newServer(
	cfg Config,
	fromLab func(string) string,
	fs avfs.VFS,
	auditLog io.Writer,
	ts Tailnet,
	self tailnet.Self,
	logger *slog.Logger,
) *server.Server {
	runner := command.Exec{}

	return &server.Server{
		Lab: &lab.Lab{
			Dir:      fromLab("."),
			FS:       fs,
			Runner:   runner,
			HubState: cfg.Lab.HubState,
			Now:      time.Now,
		},
		GitHub:   github.GitHub{Runner: runner, Owner: cfg.GitHub.Owner},
		Tailnet:  ts,
		Acting:   cfg.Callers.Acting,
		Name:     self.Name,
		Owners:   cfg.Callers.Owners,
		Addrs:    self.Addrs,
		Local:    localpeer.Lsof{Runner: runner},
		Feedback: &feedback.Store{FS: fs, Path: fromLab(cfg.Feedback.Path)},
		Audit:    audit.New(auditLog),
		Logger:   logger,
		Version:  buildVersion().GitVersion,
		Now:      time.Now,
	}
}
