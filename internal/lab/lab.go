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

// Package lab reads the state of the osapi lab from a checkout of
// osapi-lab: the lock of the hub, the agents, the builds, the logs of the
// integration suite and the denials of each VM. It also takes the lab for a
// session, and runs the recipes of the checkout that change the lab.
package lab

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/pattern"
)

// HubHost is the Host of the hub in the SSH config that the client role
// writes.
const HubHost = "lab-hub"

// namePattern is a name that is safe as one word of ssh and of a path: a VM,
// a client or a run ID.
var namePattern = pattern.New(`^[a-z0-9][a-z0-9._-]*$`)

// argPattern is an argument of a remote script. The remote shell splits
// the command line of ssh again, so an argument has no space and no quote.
var argPattern = pattern.New(`^[A-Za-z0-9._/@:+-]+$`)

// path returns a path in the checkout.
func (l *Lab) path(
	elem ...string,
) string {
	return filepath.Join(append([]string{l.Dir}, elem...)...)
}

// VMs returns the names of the VMs of the lab, in the order of
// ansible/group_vars/all.yml.
func (l *Lab) VMs() ([]string, error) {
	data, err := l.FS.ReadFile(l.path("ansible", "group_vars", "all.yml"))
	if err != nil {
		return nil, fmt.Errorf("read the VMs of the lab: %w", err)
	}

	var vars struct {
		VMs []struct {
			Name string `yaml:"name"`
		} `yaml:"lab_vms"`
	}
	if err := yaml.Unmarshal(data, &vars); err != nil {
		return nil, fmt.Errorf("read the VMs of the lab: %w", err)
	}

	names := make([]string, 0, len(vars.VMs))
	for _, vm := range vars.VMs {
		names = append(names, vm.Name)
	}

	return names, nil
}

// pickVMs returns the VMs that the caller named, or each VM of the lab when
// it named none. It refuses a name that is not a VM of the lab.
func (l *Lab) pickVMs(
	names []string,
) ([]string, error) {
	all, err := l.VMs()
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return all, nil
	}
	for _, name := range names {
		if !slices.Contains(all, name) {
			return nil, fmt.Errorf("%q is not a VM of the lab: the VMs are %v", name, all)
		}
	}

	return names, nil
}

// ssh runs a shell script on a host of the SSH config of the lab: the hub
// (HubHost) or a VM. The script reads its arguments as $1 and on.
func (l *Lab) ssh(
	ctx context.Context,
	host string,
	script string,
	args ...string,
) (command.Result, error) {
	if !namePattern.MatchString(host) {
		return command.Result{}, fmt.Errorf("%q is not a host name", host)
	}
	for _, arg := range args {
		if !argPattern.MatchString(arg) {
			return command.Result{}, fmt.Errorf("%q is not a safe argument of a remote script", arg)
		}
	}

	return l.Runner.Run(
		ctx,
		l.sshCommand(host, script, append([]string{"sh", "-s", "--"}, args...)...),
	)
}

// sshCommand is the ssh that runs a command line on a host, with stdin. The
// shell of the host joins the words of remote and splits them again.
func (l *Lab) sshCommand(
	host string,
	stdin string,
	remote ...string,
) command.Command {
	return command.Command{
		Name: "ssh",
		Args: append([]string{
			"-F", l.path(".lab", "ssh", "config"),
			"-o", "BatchMode=yes",
			"-o", "ConnectTimeout=10",
			host,
		}, remote...),
		Dir:   l.Dir,
		Stdin: []byte(stdin),
	}
}
