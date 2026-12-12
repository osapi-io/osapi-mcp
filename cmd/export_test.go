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
	"net"

	"github.com/spf13/pflag"
)

// LoadConfig is loadConfig, whose order of sources is its contract.
var LoadConfig = loadConfig

// AddFlags is addFlags, for the flags that LoadConfig reads.
var AddFlags = addFlags

// SetBuildInfo sets the ldflags variables of the build, and returns a func
// that puts them back.
func SetBuildInfo(
	v string,
	c string,
	tree string,
	d string,
	by string,
) func() {
	old := []string{version, commit, treestate, date, builtBy}
	version, commit, treestate, date, builtBy = v, c, tree, d, by

	return func() {
		version, commit, treestate, date, builtBy = old[0], old[1], old[2], old[3], old[4]
	}
}

// SetTailnet replaces the local API of Tailscale that serve uses, and
// returns a func that puts it back.
func SetTailnet(
	t Tailnet,
) func() {
	old := newTailnet
	newTailnet = func() Tailnet { return t }

	return func() { newTailnet = old }
}

// SetListen replaces how serve listens, and returns a func that puts it
// back.
func SetListen(
	fn func(network string, address string) (net.Listener, error),
) func() {
	old := listen
	listen = fn

	return func() { listen = old }
}

// NewServer is newServer, which gives each key of the config to the server.
var NewServer = newServer

// SetGetwd replaces how serve finds the working directory, and returns a
// func that puts it back.
func SetGetwd(
	fn func() (string, error),
) func() {
	old := getwd
	getwd = fn

	return func() { getwd = old }
}

// NewFlags returns the flags of serve and the persistent flags of the root
// command, unparsed.
func NewFlags() *pflag.FlagSet {
	flags := pflag.NewFlagSet("serve", pflag.ContinueOnError)
	flags.AddFlagSet(newRootCommand().PersistentFlags())
	addFlags(flags)

	return flags
}

// NewTailnet is the default of newTailnet, before a test replaces it.
var NewTailnet = newTailnet

// ColorFor is colorFor, whose rules for NO_COLOR and TERM are its own
// contract.
var ColorFor = colorFor

// Terminal is terminal, which tells a terminal file from any other writer.
var Terminal = terminal

// NewLogger is newLogger, whose level follows --debug.
var NewLogger = newLogger
