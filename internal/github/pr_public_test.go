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

package github_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/osapi-lab/internal/command"
	"github.com/osapi-io/osapi-lab/internal/command/mocks"
	"github.com/osapi-io/osapi-lab/internal/github"
)

type PRPublicTestSuite struct {
	suite.Suite

	runner *mocks.MockRunner
	gh     github.GitHub
}

func TestPRPublicTestSuite(t *testing.T) {
	suite.Run(t, new(PRPublicTestSuite))
}

func (s *PRPublicTestSuite) SetupSubTest() {
	s.runner = mocks.NewMockRunner(gomock.NewController(s.T()))
	s.gh = github.GitHub{Runner: s.runner, Owner: "osapi-io"}
}

const (
	head = "0123456789abcdef0123456789abcdef01234567"

	pullPath     = "repos/osapi-io/osapi/pulls/42"
	commentsPath = "repos/osapi-io/osapi/issues/42/comments?per_page=100"
	runsPath     = "repos/osapi-io/osapi/commits/" + head + "/check-runs?per_page=100"
	statusPath   = "repos/osapi-io/osapi/commits/" + head + "/status?per_page=100"

	pull = `{"html_url":"https://github.com/osapi-io/osapi/pull/42","title":"feat: a change","state":"open",` +
		`"merged":false,"draft":false,"mergeable_state":"clean","head":{"sha":"` + head + `","ref":"feat/change"},` +
		`"labels":[{"name":"standards-reviewed"},{"name":"code-reviewed"},{"name":"integration"}]}`
)

// answer is the output of gh api for a path, or its error.
type answer struct {
	out string
	err error
}

func (s *PRPublicTestSuite) TestPR() {
	comments := `[[` +
		`{"html_url":"https://github.com/c/1","body":"Standards review at 99999999. Changes needed."},` +
		`{"html_url":"https://github.com/c/2","body":"A comment of the author, at 01234567."}` +
		`],[` +
		`{"html_url":"https://github.com/c/3","body":"Standards re-review at 01234567. Approved.\nThe text is STE."},` +
		`{"html_url":"https://github.com/c/4","body":"Code review: clean at 0123456789."},` +
		`{"html_url":"https://github.com/c/5","body":"code re-review: clean at fedcba98."}` +
		`]]`
	allChecks := `[{"check_runs":[{"name":"go-vet","status":"completed","conclusion":"success","html_url":"https://github.com/r/1"},` +
		`{"name":"docs","status":"completed","conclusion":"skipped","html_url":"https://github.com/r/2"}]},` +
		`{"check_runs":[{"name":"lint","status":"completed","conclusion":"neutral","html_url":"https://github.com/r/3"}]}]`
	status := `[{"statuses":[{"context":"codecov/patch","state":"success","target_url":"https://example.com/cov"}]}]`

	reviewed := github.PR{
		Repo:           "osapi-io/osapi",
		Number:         42,
		URL:            "https://github.com/osapi-io/osapi/pull/42",
		Title:          "feat: a change",
		State:          "open",
		MergeableState: "clean",
		Head:           head,
		Branch:         "feat/change",
		Labels:         []string{"standards-reviewed", "code-reviewed", "integration"},
		Standards: github.Review{
			Labelled:  true,
			Comment:   "https://github.com/c/3",
			Summary:   "Standards re-review at 01234567. Approved.",
			NamesHead: true,
		},
		Code: github.Review{
			Labelled: true,
			Comment:  "https://github.com/c/5",
			Summary:  "code re-review: clean at fedcba98.",
		},
		ChecksState: "success",
		Checks: []github.Check{
			{
				Name:       "go-vet",
				Status:     "completed",
				Conclusion: "success",
				URL:        "https://github.com/r/1",
			},
			{
				Name:       "docs",
				Status:     "completed",
				Conclusion: "skipped",
				URL:        "https://github.com/r/2",
			},
			{
				Name:       "lint",
				Status:     "completed",
				Conclusion: "neutral",
				URL:        "https://github.com/r/3",
			},
			{Name: "codecov/patch", Status: "success", URL: "https://example.com/cov"},
		},
	}
	bare := github.PR{
		Repo:   "osapi-io/osapi",
		Number: 42,
		URL:    "https://github.com/osapi-io/osapi/pull/42",
		State:  "closed",
		Merged: true,
		Head:   head,
		Labels: []string{},
	}
	bareOut := `{"html_url":"https://github.com/osapi-io/osapi/pull/42","state":"closed","merged":true,"head":{"sha":"` + head + `"}}`

	tests := []struct {
		name    string
		repo    string
		number  int
		answers map[string]answer
		want    func() github.PR
		wantErr string
	}{
		{
			name:   "a pull request with both reviews, the last comment of each, and green checks",
			repo:   "osapi",
			number: 42,
			answers: map[string]answer{
				pullPath: {
					out: pull,
				},
				commentsPath: {out: comments},
				runsPath:     {out: allChecks},
				statusPath:   {out: status},
			},
			want: func() github.PR { return reviewed },
		},
		{
			name:   "a repository with its owner, with no comment and no check",
			repo:   "osapi-io/osapi",
			number: 42,
			answers: map[string]answer{
				pullPath: {
					out: bareOut,
				},
				commentsPath: {out: `[[]]`},
				runsPath:     {out: `[{"check_runs":[]}]`},
				statusPath:   {out: `[{"statuses":[]}]`},
			},
			want: func() github.PR {
				pr := bare
				pr.ChecksState = "none"
				pr.Checks = []github.Check{}

				return pr
			},
		},
		{
			name:   "a check run that is not complete is pending",
			repo:   "osapi",
			number: 42,
			answers: map[string]answer{
				pullPath: {
					out: bareOut,
				},
				commentsPath: {out: `[[]]`},
				statusPath:   {out: `[{"statuses":[]}]`},
				runsPath:     {out: `[{"check_runs":[{"name":"unit 0","status":"in_progress"}]}]`},
			},
			want: func() github.PR {
				pr := bare
				pr.ChecksState = "pending"
				pr.Checks = []github.Check{{Name: "unit 0", Status: "in_progress"}}

				return pr
			},
		},
		{
			name:   "a commit status that is pending",
			repo:   "osapi",
			number: 42,
			answers: map[string]answer{
				pullPath: {
					out: bareOut,
				},
				commentsPath: {out: `[[]]`},
				runsPath:     {out: `[{"check_runs":[]}]`},
				statusPath: {
					out: `[{"statuses":[{"context":"codecov/patch","state":"pending"}]}]`,
				},
			},
			want: func() github.PR {
				pr := bare
				pr.ChecksState = "pending"
				pr.Checks = []github.Check{{Name: "codecov/patch", Status: "pending"}}

				return pr
			},
		},
		{
			name:   "a failed check run wins over a pending one",
			repo:   "osapi",
			number: 42,
			answers: map[string]answer{
				pullPath: {
					out: bareOut,
				},
				commentsPath: {out: `[[]]`},
				statusPath:   {out: `[{"statuses":[]}]`},
				runsPath: {
					out: `[{"check_runs":[{"name":"unit 0","status":"in_progress"},{"name":"unit 1","status":"completed","conclusion":"failure"}]}]`,
				},
			},
			want: func() github.PR {
				pr := bare
				pr.ChecksState = "failure"
				pr.Checks = []github.Check{
					{Name: "unit 0", Status: "in_progress"},
					{Name: "unit 1", Status: "completed", Conclusion: "failure"},
				}

				return pr
			},
		},
		{
			name:   "a commit status that failed",
			repo:   "osapi",
			number: 42,
			answers: map[string]answer{
				pullPath: {
					out: bareOut,
				},
				commentsPath: {out: `[[]]`},
				runsPath:     {out: `[{"check_runs":[]}]`},
				statusPath:   {out: `[{"statuses":[{"context":"codecov/patch","state":"error"}]}]`},
			},
			want: func() github.PR {
				pr := bare
				pr.ChecksState = "failure"
				pr.Checks = []github.Check{{Name: "codecov/patch", Status: "error"}}

				return pr
			},
		},
		{
			name:    "a repository of a different owner",
			repo:    "example/osapi",
			number:  42,
			wantErr: `"example/osapi" is not a repository of osapi-io`,
		},
		{
			name:    "a repository name with a path in it",
			repo:    "osapi-io/osapi/../x",
			number:  42,
			wantErr: `"osapi-io/osapi/../x" is not a repository of osapi-io`,
		},
		{
			name:    "a repository name that is a dot directory",
			repo:    "osapi-io/..",
			number:  42,
			wantErr: `"osapi-io/.." is not a repository of osapi-io`,
		},
		{
			name:    "a number that is not a pull request",
			repo:    "osapi",
			wantErr: "0 is not the number of a pull request",
		},
		{
			name:   "gh fails",
			repo:   "osapi",
			number: 42,
			answers: map[string]answer{
				pullPath: {
					err: &command.ExitError{Name: "gh", Code: 1, Stderr: "HTTP 404: Not Found"},
				},
			},
			wantErr: "gh api repos/osapi-io/osapi/pulls/42: gh exited 1: HTTP 404: Not Found",
		},
		{
			name:    "gh writes no JSON",
			repo:    "osapi",
			number:  42,
			answers: map[string]answer{pullPath: {out: "not json"}},
			wantErr: "gh api repos/osapi-io/osapi/pulls/42: decode:",
		},
		{
			name:   "the comments fail",
			repo:   "osapi",
			number: 42,
			answers: map[string]answer{
				pullPath:     {out: bareOut},
				commentsPath: {err: &command.ExitError{Name: "gh", Code: 1}},
			},
			wantErr: "gh api " + commentsPath + ": gh exited 1",
		},
		{
			name:   "the check runs fail",
			repo:   "osapi",
			number: 42,
			answers: map[string]answer{
				pullPath: {
					out: bareOut,
				},
				commentsPath: {out: `[[]]`},
				runsPath:     {err: &command.ExitError{Name: "gh", Code: 1}},
			},
			wantErr: "gh api " + runsPath + ": gh exited 1",
		},
		{
			name:   "the commit status fails",
			repo:   "osapi",
			number: 42,
			answers: map[string]answer{
				pullPath: {
					out: bareOut,
				},
				commentsPath: {out: `[[]]`},
				runsPath:     {out: `[]`},
				statusPath:   {err: &command.ExitError{Name: "gh", Code: 1}},
			},
			wantErr: "gh api " + statusPath + ": gh exited 1",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.runner.EXPECT().
				Run(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, cmd command.Command) (command.Result, error) {
					s.Equal("gh", cmd.Name)
					path := cmd.Args[len(cmd.Args)-1]
					want := []string{"api", path}
					if strings.Contains(path, "?") {
						want = []string{"api", "--paginate", "--slurp", path}
					}
					s.Equal(want, cmd.Args)
					a := tt.answers[path]

					return command.Result{Stdout: []byte(a.out)}, a.err
				}).
				Times(len(tt.answers))

			got, err := s.gh.PR(context.Background(), tt.repo, tt.number)

			if tt.wantErr != "" {
				s.ErrorContains(err, tt.wantErr)

				return
			}
			s.NoError(err)
			s.Equal(tt.want(), got)
		})
	}
}
