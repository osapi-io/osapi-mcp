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
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/osapi-mcp/internal/lab"
)

type BuildsPublicTestSuite struct {
	suite.Suite

	fs  *memfs.MemFS
	lab *lab.Lab
}

func TestBuildsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(BuildsPublicTestSuite))
}

func (s *BuildsPublicTestSuite) SetupSubTest() {
	_, s.fs, s.lab = newLab(s.T())
}

func (s *BuildsPublicTestSuite) TestBuilds() {
	tests := []struct {
		name    string
		files   map[string]string
		dirs    []string
		want    []lab.Build
		wantErr string
	}{
		{
			name: "a build for each OS",
			files: map[string]string{
				".lab/bin/darwin.REVISION": "main@0123456789\n",
				".lab/bin/darwin.TAG":      "0123456789\n",
				".lab/bin/linux.REVISION":  "main@0123456789 (dirty)\n",
				".lab/bin/linux.TAG":       "0123456789-dirty\n",
			},
			want: []lab.Build{
				{OS: "darwin", Revision: "main@0123456789", Tag: "0123456789"},
				{OS: "linux", Revision: "main@0123456789 (dirty)", Tag: "0123456789-dirty"},
			},
		},
		{
			name:  "a checkout that built darwin only, with no tag",
			files: map[string]string{".lab/bin/darwin.REVISION": "main@0123456789\n"},
			want:  []lab.Build{{OS: "darwin", Revision: "main@0123456789"}},
		},
		{
			name: "a checkout with no build",
		},
		{
			name:    "a REVISION that is a directory",
			dirs:    []string{".lab/bin/darwin.REVISION"},
			wantErr: "read the darwin build:",
		},
		{
			name:    "a TAG that is a directory",
			files:   map[string]string{".lab/bin/darwin.REVISION": "main@0123456789\n"},
			dirs:    []string{".lab/bin/darwin.TAG"},
			wantErr: "read the darwin build:",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			for name, data := range tt.files {
				writeFile(s.T(), s.fs, name, data)
			}
			for _, dir := range tt.dirs {
				s.Require().NoError(s.fs.MkdirAll(labDir+"/"+dir, 0o755))
			}

			got, err := s.lab.Builds()

			if tt.wantErr != "" {
				s.ErrorContains(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
