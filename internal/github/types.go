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

package github

import "github.com/osapi-io/osapi-lab/internal/command"

// GitHub reads the pull requests of one owner through the gh CLI, with the
// REST API, which the agents of the owner share a quota of.
type GitHub struct {
	Runner command.Runner
	// Owner is the only owner whose repositories it reads, such as osapi-io.
	Owner string
}

// PR is the state of a pull request for its merge: its head, its review
// labels and the review comments that name the head, and its checks.
type PR struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	// State is open or closed.
	State  string `json:"state"`
	Merged bool   `json:"merged"`
	Draft  bool   `json:"draft"`
	// MergeableState is GitHub's mergeable_state, such as clean, dirty
	// (a conflict), blocked or unknown.
	MergeableState string   `json:"mergeable_state"`
	Head           string   `json:"head"`
	Branch         string   `json:"branch"`
	Labels         []string `json:"labels"`
	// Standards is the standards review: the label standards-reviewed and
	// the last comment of the review.
	Standards Review `json:"standards"`
	// Code is the code review: the label code-reviewed and the last
	// comment of the review.
	Code Review `json:"code"`
	// ChecksState is success, pending, failure or none. None is not
	// success: a head with no checks is not green.
	ChecksState string  `json:"checks_state"`
	Checks      []Check `json:"checks"`
}

// Review is one of the two reviews of a pull request.
type Review struct {
	// Labelled is true when the pull request has the pass label of the
	// review.
	Labelled bool `json:"labelled"`
	// Comment is the URL of the last comment of the review.
	Comment string `json:"comment,omitempty"`
	// Summary is the first line of that comment, such as "Standards review
	// at 0123abcd. Approved."
	Summary string `json:"summary,omitempty"`
	// NamesHead is true when that comment names the current head. An
	// approval of an earlier head does not count.
	NamesHead bool `json:"names_head"`
}

// Check is one check run, or one commit status, of the head.
type Check struct {
	Name string `json:"name"`
	// Status is queued, in_progress or completed for a check run, and
	// pending, success, failure or error for a commit status.
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	URL        string `json:"url,omitempty"`
}

// issueComment is a comment of a pull request, as the REST API gives it.
type issueComment struct {
	URL  string `json:"html_url"`
	Body string `json:"body"`
}

// checkRunPage is one page of the check runs of a commit.
type checkRunPage struct {
	CheckRuns []struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		URL        string `json:"html_url"`
	} `json:"check_runs"`
}

// statusPage is one page of the combined status of a commit.
type statusPage struct {
	Statuses []struct {
		Context string `json:"context"`
		State   string `json:"state"`
		URL     string `json:"target_url"`
	} `json:"statuses"`
}
