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

package server

import (
	"context"
	"time"

	"github.com/osapi-io/osapi-mcp/internal/caller"
	"github.com/osapi-io/osapi-mcp/internal/feedback"
	"github.com/osapi-io/osapi-mcp/internal/github"
	"github.com/osapi-io/osapi-mcp/internal/lab"
)

// Lab is the part of the lab that the tools read and change.
type Lab interface {
	Lock(ctx context.Context) (lab.Lock, error)
	Agents(ctx context.Context) ([]lab.Agent, error)
	Controller(ctx context.Context) (lab.Controller, error)
	Builds() ([]lab.Build, error)
	IntSummary(
		runID string,
		vms []string,
		clients []string,
	) (lab.IntSummary, error)
	Denials(
		ctx context.Context,
		vms []string,
		since time.Time,
	) ([]lab.VMDenials, error)
	TakeSession(
		ctx context.Context,
		name string,
	) (lab.Lock, error)
	GiveBackSession(
		ctx context.Context,
		name string,
	) (lab.Lock, error)
	Bump(
		ctx context.Context,
		in lab.RunInput,
		ended func(lab.Run),
	) (lab.Run, error)
	Int(
		ctx context.Context,
		in lab.RunInput,
		ended func(lab.Run),
	) (lab.Run, error)
	Run(
		ctx context.Context,
		id string,
	) (lab.Run, error)
	RequestTeardown(
		ctx context.Context,
		by caller.Caller,
		session string,
	) (lab.Run, error)
	Approve(
		ctx context.Context,
		by caller.Caller,
		id string,
		ended func(lab.Run),
	) (lab.Run, error)
	Exec(
		ctx context.Context,
		by caller.Caller,
		vm string,
		script string,
	) (lab.ExecResult, error)
}

// Identifier names the caller at a remote address: Tailscale for a peer of
// the tailnet, or the OS for a process of this machine on loopback.
type Identifier interface {
	WhoIs(
		ctx context.Context,
		remoteAddr string,
	) (caller.Caller, error)
}

// Feedback keeps what the agents say would help them.
type Feedback interface {
	Add(
		ctx context.Context,
		e feedback.Entry,
	) error
	List(
		ctx context.Context,
		limit int,
	) (feedback.List, error)
}

// GitHub reads the pull requests of the owner.
type GitHub interface {
	PR(
		ctx context.Context,
		repo string,
		number int,
	) (github.PR, error)
}
