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

package lab

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// buildOSes are the OSes that the build role of the lab compiles.
var buildOSes = []string{"darwin", "linux"}

// Builds returns the last build of osapi in the checkout, for each OS that
// has one. The build role records it in .lab/bin/<os>.REVISION and .TAG.
func (l *Lab) Builds() ([]Build, error) {
	var builds []Build
	for _, os := range buildOSes {
		revision, err := l.FS.ReadFile(l.path(".lab", "bin", os+".REVISION"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read the %s build: %w", os, err)
		}
		tag, err := l.FS.ReadFile(l.path(".lab", "bin", os+".TAG"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read the %s build: %w", os, err)
		}
		builds = append(builds, Build{
			OS:       os,
			Revision: strings.TrimSpace(string(revision)),
			Tag:      strings.TrimSpace(string(tag)),
		})
	}

	return builds, nil
}
