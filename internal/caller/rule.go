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

package caller

import (
	"errors"
	"slices"
)

// Rule names a caller of the tailnet in the config: a node and the login of
// its user, or the tags of a tagged node. The login alone names no caller,
// because each node of a user has it.
type Rule struct {
	Node  string   `mapstructure:"node"`
	Login string   `mapstructure:"login"`
	Tags  []string `mapstructure:"tags"`
}

// Validate returns an error when the rule does not name a caller.
func (r Rule) Validate() error {
	user := r.Node != "" && r.Login != ""
	if len(r.Tags) == 0 && user {
		return nil
	}
	if len(r.Tags) > 0 && r.Node == "" && r.Login == "" && !slices.Contains(r.Tags, "") {
		return nil
	}

	return errors.New("name a node and its login, or only tags")
}

// Match reports whether c is the caller that the rule names. A tagged caller
// has each tag of the rule. A rule that is not valid matches no caller.
func (r Rule) Match(
	c Caller,
) bool {
	if r.Validate() != nil {
		return false
	}
	for _, tag := range r.Tags {
		if !slices.Contains(c.Tags, tag) {
			return false
		}
	}

	return len(r.Tags) > 0 || (c.Node == r.Node && c.Login == r.Login)
}
