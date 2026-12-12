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

// Package command runs a program on this machine for the tools of the lab
// server, such as ssh, gh and the osapi client.
package command

import (
	"context"
	"io"
)

// Command is one program to run, with its arguments.
type Command struct {
	// Name is the program, such as ssh. The server looks for it on PATH.
	Name string
	// Args are the arguments, one item each. No shell reads them.
	Args []string
	// Dir is the working directory. Empty is the directory of the server.
	Dir string
	// Env is added to the environment of the server.
	Env []string
	// Stdin is the standard input. Nil is no input.
	Stdin []byte
	// Output gets stdout and stderr while the program runs, such as a log
	// of a long run. The Result then has no output. Nil keeps the output for
	// the Result.
	Output io.Writer
}

// Result is the output of a program.
type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// Runner runs a program and waits until it ends.
type Runner interface {
	// Run returns an *ExitError, with the Result, when the program exits
	// with a code that is not zero.
	Run(
		ctx context.Context,
		cmd Command,
	) (Result, error)
}

// ExitError is a program that ended with a code that is not zero.
type ExitError struct {
	Name   string
	Code   int
	Stderr string
}
