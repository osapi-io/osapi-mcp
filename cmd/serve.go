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
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"time"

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
)

// What serve uses from outside the process. A test replaces them.
var (
	newTailnet = func() Tailnet { return tailnet.NewLocal() }
	listen     = net.Listen
	getwd      = os.Getwd
)

// shutdownTimeout is how long the calls that run get to end after a signal.
const shutdownTimeout = 10 * time.Second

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

			return serve(c.Context(), cfg, slog.New(slog.NewTextHandler(c.ErrOrStderr(), nil)))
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

	ts := newTailnet()
	addrs, err := ts.Addrs(ctx)
	if err != nil {
		return err
	}

	runner := command.Exec{}
	srv := &server.Server{
		Lab:      &lab.Lab{Dir: dir, FS: fs, Runner: runner, HubState: cfg.Lab.HubState},
		GitHub:   github.GitHub{Runner: runner, Owner: cfg.GitHub.Owner},
		Tailnet:  ts,
		Local:    localpeer.Lsof{Runner: runner},
		Feedback: &feedback.Store{FS: fs, Path: fromLab(cfg.Feedback.Path)},
		Audit:    audit.New(f),
		Logger:   logger,
		Version:  buildVersion().GitVersion,
		Now:      time.Now,
	}
	httpServer := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	// Loopback is for the agents that run on this machine. The tailnet
	// addresses are for each other machine. No other address listens.
	addrs = append(addrs, netip.AddrFrom4([4]byte{127, 0, 0, 1}))
	// Each address listens before any serves: when one cannot listen, the
	// server closes the others and serves none.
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
	errs := make(chan error, len(listeners))
	for _, ln := range listeners {
		logger.Info(
			"osapi-mcp listens",
			"url",
			fmt.Sprintf("http://%s%s", ln.Addr(), server.Path),
			"lab",
			dir,
		)
		go func() { errs <- httpServer.Serve(ln) }()
	}

	var serveErr error
	select {
	case <-ctx.Done():
	case err := <-errs:
		serveErr = fmt.Errorf("serve: %w", err)
	}

	// The signal canceled ctx. The shutdown gets its own time to end the
	// calls that run.
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	return errors.Join(serveErr, httpServer.Shutdown(shutdown))
}
