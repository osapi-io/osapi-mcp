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

package lab_test

import (
	"strings"
	"testing"
	"time"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type IntSummaryPublicTestSuite struct {
	suite.Suite

	fs  *memfs.MemFS
	lab *lab.Lab
}

func TestIntSummaryPublicTestSuite(t *testing.T) {
	suite.Run(t, new(IntSummaryPublicTestSuite))
}

func (s *IntSummaryPublicTestSuite) SetupSubTest() {
	_, s.fs, s.lab = newLab(s.T())
}

// passLog is a log of a suite that passed.
const passLog = `go test -tags integration -v -count=1 ./test/integration/...
=== RUN   TestAgentSuite
--- PASS: TestAgentSuite (1.00s)
PASS
ok  	github.com/osapi-io/osapi/test/integration	612.5s
`

// failLog is a log of a suite with two failed subtests.
const failLog = `go test -tags integration -v -count=1 ./test/integration/...
=== RUN   TestBehaviorSuite
--- FAIL: TestBehaviorSuite (3.00s)
    --- FAIL: TestBehaviorSuite/TestWrites (2.00s)
        --- FAIL: TestBehaviorSuite/TestWrites/ntp_create (1.00s)
        --- FAIL: TestBehaviorSuite/TestWrites/schedule_create (1.00s)
--- FAIL: TestScenarioSuite (60.00s)
FAIL
FAIL	github.com/osapi-io/osapi/test/integration	1003.874s
FAIL
error: recipe ` + "`go-unit-int`" + ` failed on line 226 with exit code 1
`

// knownFile names one failure on fedora-1 through cli, and one on each VM.
const knownFile = `- test: TestBehaviorSuite/TestWrites/ntp_create
  issue: https://github.com/osapi-io/osapi/issues/1
  vms: [fedora-1]
  clients: [cli]
- test: TestScenarioSuite
  issue: https://github.com/osapi-io/osapi/issues/2
`

func (s *IntSummaryPublicTestSuite) TestIntSummary() {
	finished := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	buildErr := "line\n" + strings.Repeat("x\n", 25) + "error: recipe `go-unit-int` failed"

	tests := []struct {
		name    string
		runID   string
		vms     []string
		clients []string
		vars    bool
		files   map[string]string
		dirs    []string
		want    lab.IntSummary
		wantErr string
	}{
		{
			name: "each VM of the lab through the clients that it ran, split into new and known",
			vars: true,
			files: map[string]string{
				".lab/int/ubuntu-1-cli.log": passLog,
				".lab/int/fedora-1-cli.log": failLog,
				".lab/int/fedora-1-sdk.log": failLog,
				"known-failures.yaml":       knownFile,
			},
			want: lab.IntSummary{Dir: ".lab/int", Results: []lab.IntResult{
				{
					VM:       "ubuntu-1",
					Client:   "cli",
					Status:   "pass",
					Duration: "612.5s",
					Finished: &finished,
					Log:      ".lab/int/ubuntu-1-cli.log",
				},
				{
					VM:       "fedora-1",
					Client:   "cli",
					Status:   "fail",
					Duration: "1003.874s",
					Finished: &finished,
					Log:      ".lab/int/fedora-1-cli.log",
					New:      []string{"TestBehaviorSuite/TestWrites/schedule_create"},
					Known: []lab.KnownFailure{
						{
							Test:  "TestBehaviorSuite/TestWrites/ntp_create",
							Issue: "https://github.com/osapi-io/osapi/issues/1",
						},
						{
							Test:  "TestScenarioSuite",
							Issue: "https://github.com/osapi-io/osapi/issues/2",
						},
					},
				},
				{
					VM:       "fedora-1",
					Client:   "sdk",
					Status:   "fail",
					Duration: "1003.874s",
					Finished: &finished,
					Log:      ".lab/int/fedora-1-sdk.log",
					New: []string{
						"TestBehaviorSuite/TestWrites/ntp_create",
						"TestBehaviorSuite/TestWrites/schedule_create",
					},
					Known: []lab.KnownFailure{
						{
							Test:  "TestScenarioSuite",
							Issue: "https://github.com/osapi-io/osapi/issues/2",
						},
					},
				},
			}},
		},
		{
			name:    "a known failure of a different VM is new",
			vms:     []string{"ubuntu-1"},
			clients: []string{"cli"},
			files: map[string]string{
				".lab/int/ubuntu-1-cli.log": failLog,
				"known-failures.yaml":       knownFile,
			},
			want: lab.IntSummary{Dir: ".lab/int", Results: []lab.IntResult{
				{
					VM:       "ubuntu-1",
					Client:   "cli",
					Status:   "fail",
					Duration: "1003.874s",
					Finished: &finished,
					Log:      ".lab/int/ubuntu-1-cli.log",
					New: []string{
						"TestBehaviorSuite/TestWrites/ntp_create",
						"TestBehaviorSuite/TestWrites/schedule_create",
					},
					Known: []lab.KnownFailure{
						{
							Test:  "TestScenarioSuite",
							Issue: "https://github.com/osapi-io/osapi/issues/2",
						},
					},
				},
			}},
		},
		{
			name: "a VM with no log is missing through each client",
			vms:  []string{"ubuntu-1"},
			want: lab.IntSummary{Dir: ".lab/int", Results: []lab.IntResult{
				{
					VM:     "ubuntu-1",
					Client: "cli",
					Status: "missing",
					Log:    ".lab/int/ubuntu-1-cli.log",
				},
				{
					VM:     "ubuntu-1",
					Client: "sdk",
					Status: "missing",
					Log:    ".lab/int/ubuntu-1-sdk.log",
				},
			}},
		},
		{
			name:    "a client that the caller names is missing with no log",
			vms:     []string{"ubuntu-1"},
			clients: []string{"cli", "sdk"},
			files:   map[string]string{".lab/int/ubuntu-1-cli.log": ""},
			want: lab.IntSummary{Dir: ".lab/int", Results: []lab.IntResult{
				{
					VM:       "ubuntu-1",
					Client:   "cli",
					Status:   "incomplete",
					Finished: &finished,
					Log:      ".lab/int/ubuntu-1-cli.log",
				},
				{
					VM:     "ubuntu-1",
					Client: "sdk",
					Status: "missing",
					Log:    ".lab/int/ubuntu-1-sdk.log",
				},
			}},
		},
		{
			name: "a run that matched no test fails",
			vms:  []string{"ubuntu-1"},
			files: map[string]string{
				".lab/int/ubuntu-1-cli.log": "ok  \tgithub.com/osapi-io/osapi/test/integration\t0.077s [no tests to run]\n",
			},
			want: lab.IntSummary{Dir: ".lab/int", Results: []lab.IntResult{
				{
					VM:       "ubuntu-1",
					Client:   "cli",
					Status:   "fail",
					Duration: "0.077s",
					Finished: &finished,
					Log:      ".lab/int/ubuntu-1-cli.log",
					Tail:     "ok  \tgithub.com/osapi-io/osapi/test/integration\t0.077s [no tests to run]",
				},
			}},
		},
		{
			name:    "a run by its ID, for the VMs and the client named",
			runID:   "int-20261206-180000",
			vms:     []string{"laptop"},
			clients: []string{"cli"},
			files: map[string]string{
				".lab/runs/int-20261206-180000/int/laptop-cli.log": "=== RUN   TestAgentSuite\n",
			},
			want: lab.IntSummary{Dir: ".lab/runs/int-20261206-180000/int", Results: []lab.IntResult{
				{
					VM:       "laptop",
					Client:   "cli",
					Status:   "incomplete",
					Finished: &finished,
					Log:      ".lab/runs/int-20261206-180000/int/laptop-cli.log",
				},
			}},
		},
		{
			name:    "a failure with no failed test keeps the end of the log",
			vms:     []string{"ubuntu-1"},
			clients: []string{"cli"},
			files:   map[string]string{".lab/int/ubuntu-1-cli.log": buildErr},
			want: lab.IntSummary{Dir: ".lab/int", Results: []lab.IntResult{
				{
					VM:       "ubuntu-1",
					Client:   "cli",
					Status:   "fail",
					Finished: &finished,
					Log:      ".lab/int/ubuntu-1-cli.log",
					Tail:     strings.Repeat("x\n", 19) + "error: recipe `go-unit-int` failed",
				},
			}},
		},
		{
			name:    "a build that failed has no time",
			vms:     []string{"ubuntu-1"},
			clients: []string{"cli"},
			files: map[string]string{
				".lab/int/ubuntu-1-cli.log": "FAIL\tgithub.com/osapi-io/osapi/test/integration [build failed]\n",
			},
			want: lab.IntSummary{Dir: ".lab/int", Results: []lab.IntResult{
				{
					VM:       "ubuntu-1",
					Client:   "cli",
					Status:   "fail",
					Finished: &finished,
					Log:      ".lab/int/ubuntu-1-cli.log",
					Tail:     "FAIL\tgithub.com/osapi-io/osapi/test/integration [build failed]",
				},
			}},
		},
		{
			name:    "a run ID that is not a name",
			runID:   "../secrets",
			wantErr: `"../secrets" is not a run ID`,
		},
		{
			name:    "a run that does not exist",
			runID:   "int-1",
			wantErr: `no run "int-1":`,
		},
		{
			name:    "a VM name that is not a name",
			vms:     []string{"-oProxyCommand=x"},
			wantErr: `"-oProxyCommand=x" is not a name of a VM or a client`,
		},
		{
			name:    "a lab with no group_vars",
			wantErr: "read the VMs of the lab:",
		},
		{
			name:    "a log that cannot be read",
			vms:     []string{"ubuntu-1"},
			clients: []string{"cli"},
			dirs:    []string{".lab/int/ubuntu-1-cli.log"},
			wantErr: "read .lab/int/ubuntu-1-cli.log:",
		},
		{
			name:    "a log that cannot be found for an error that is not a missing file",
			vms:     []string{"ubuntu-1"},
			clients: []string{"cli"},
			files:   map[string]string{".lab/int": "a file, not a directory"},
			wantErr: "read .lab/int/ubuntu-1-cli.log:",
		},
		{
			name:    "a known failures file that cannot be read",
			vms:     []string{"ubuntu-1"},
			dirs:    []string{"known-failures.yaml"},
			wantErr: "read known-failures.yaml:",
		},
		{
			name:    "a known failure with no issue",
			vms:     []string{"ubuntu-1"},
			files:   map[string]string{"known-failures.yaml": "- test: TestAgentSuite\n"},
			wantErr: "read known-failures.yaml: entry 1 needs a test and the URL of its issue",
		},
		{
			name:    "a known failures file that is not YAML",
			vms:     []string{"ubuntu-1"},
			files:   map[string]string{"known-failures.yaml": "- [\n"},
			wantErr: "read known-failures.yaml: yaml:",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.vars {
				writeFile(s.T(), s.fs, "ansible/group_vars/all.yml", groupVars)
			}
			for name, data := range tt.files {
				writeFile(s.T(), s.fs, name, data)
				s.Require().NoError(s.fs.Chtimes(labDir+"/"+name, finished, finished))
			}
			for _, dir := range tt.dirs {
				s.Require().NoError(s.fs.MkdirAll(labDir+"/"+dir, 0o755))
			}

			got, err := s.lab.IntSummary(tt.runID, tt.vms, tt.clients)

			if tt.wantErr != "" {
				s.ErrorContains(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
