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
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// KnownFailuresFile is the file of the checkout that names each known
// failure of the integration suite, and its issue.
const KnownFailuresFile = "known-failures.yaml"

// knownFailures reads KnownFailuresFile. A checkout with no file has no
// known failures.
func (l *Lab) knownFailures() ([]KnownFailure, error) {
	data, err := l.FS.ReadFile(l.path(KnownFailuresFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", KnownFailuresFile, err)
	}

	var known []KnownFailure
	if err := yaml.Unmarshal(data, &known); err != nil {
		return nil, fmt.Errorf("read %s: %w", KnownFailuresFile, err)
	}
	for i, k := range known {
		if k.Test == "" || !strings.HasPrefix(k.Issue, "https://") {
			return nil, fmt.Errorf(
				"read %s: entry %d needs a test and the URL of its issue",
				KnownFailuresFile,
				i+1,
			)
		}
	}

	return known, nil
}

// match returns the entry that covers the failure of test on vm through
// client.
func match(
	known []KnownFailure,
	test string,
	vm string,
	client string,
) (KnownFailure, bool) {
	for _, k := range known {
		if test != k.Test && !strings.HasPrefix(test, k.Test+"/") {
			continue
		}
		if len(k.VMs) > 0 && !slices.Contains(k.VMs, vm) {
			continue
		}
		if len(k.Clients) > 0 && !slices.Contains(k.Clients, client) {
			continue
		}

		return KnownFailure{Test: test, Issue: k.Issue}, true
	}

	return KnownFailure{}, false
}
