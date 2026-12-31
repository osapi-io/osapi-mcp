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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/osapi-io/osapi-mcp/internal/lab"
)

// VMExecInput is one command for one VM.
type VMExecInput struct {
	VM      string `json:"vm"      jsonschema:"the name of the VM, such as ubuntu-1"`
	Command string `json:"command" jsonschema:"the command, which sh reads; 8000 bytes at most, with no secret in it" audit:"text"`
}

func (s *Server) addVMExec(
	srv *mcp.Server,
) error {
	return addActingTool(s, srv, &mcp.Tool{
		Name: "vm_exec",
		Description: "Run one shell command on a VM, and give its exit code and its output. It runs as a user " +
			"with no rights and no stdin: it cannot use sudo, systemctl, the journal or the network, and reads what each " +
			"user of the VM can read, such as ps, ss, ip, df and the world-readable files. The file system is " +
			"read-only, with a /tmp of its own. The command and what it left in the background stop after 60 " +
			"seconds, or when the command ends. It has 128 MiB of memory, 64 processes and a quarter of one " +
			"CPU. The tool gives the first 64 KiB of the output. It does not need the lock of the lab. Each " +
			"user of the VM can read the arguments of the programs that it starts, and the server keeps the " +
			"command, so write no secret in it.",
	}, s.vmExec)
}

func (s *Server) vmExec(
	ctx context.Context,
	in VMExecInput,
) (lab.ExecResult, error) {
	c := callFrom(ctx)
	result, err := s.Lab.Exec(ctx, c.caller, in.VM, in.Command)
	c.record = result.Record

	return result, err
}
