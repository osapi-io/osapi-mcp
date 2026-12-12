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

// Package github reads the state of a pull request of osapi-io for its
// merge, through the gh CLI and the REST API.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/osapi-io/osapi-mcp/internal/command"
	"github.com/osapi-io/osapi-mcp/internal/pattern"
)

// The pass labels of the two reviews.
const (
	StandardsLabel = "standards-reviewed"
	CodeLabel      = "code-reviewed"
)

var (
	// repoPattern is the name of a repository.
	repoPattern = pattern.New(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	// reviewPattern is the start of a comment of a review, such as
	// "Standards review at" or "Code re-review:".
	reviewPattern = pattern.New(`(?i)^\s*(standards|code)\s+(re-)?review\b`)
	// shaPattern is a commit, as a review comment names it.
	shaPattern = pattern.New(`\b[0-9a-f]{7,40}\b`)
)

// PR reads a pull request of repo, a name such as osapi or owner/osapi.
func (g GitHub) PR(
	ctx context.Context,
	repo string,
	number int,
) (PR, error) {
	repo, err := g.repo(repo)
	if err != nil {
		return PR{}, err
	}
	if number < 1 {
		return PR{}, fmt.Errorf("%d is not the number of a pull request", number)
	}
	base := "repos/" + repo

	var pull struct {
		URL            string `json:"html_url"`
		Title          string `json:"title"`
		State          string `json:"state"`
		Merged         bool   `json:"merged"`
		Draft          bool   `json:"draft"`
		MergeableState string `json:"mergeable_state"`
		Head           struct {
			SHA string `json:"sha"`
			Ref string `json:"ref"`
		} `json:"head"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
	}
	if err := g.run(ctx, base+"/pulls/"+strconv.Itoa(number), &pull); err != nil {
		return PR{}, err
	}

	pr := PR{
		Repo:           repo,
		Number:         number,
		URL:            pull.URL,
		Title:          pull.Title,
		State:          pull.State,
		Merged:         pull.Merged,
		Draft:          pull.Draft,
		MergeableState: pull.MergeableState,
		Head:           pull.Head.SHA,
		Branch:         pull.Head.Ref,
		Labels:         []string{},
	}
	for _, l := range pull.Labels {
		pr.Labels = append(pr.Labels, l.Name)
	}

	if err := g.reviews(ctx, base, &pr); err != nil {
		return PR{}, err
	}
	if err := g.checks(ctx, base, &pr); err != nil {
		return PR{}, err
	}

	return pr, nil
}

// repo returns owner/name for a name of a repository of the owner.
func (g GitHub) repo(
	repo string,
) (string, error) {
	owner, name, found := strings.Cut(repo, "/")
	if !found {
		owner, name = g.Owner, repo
	}
	if owner != g.Owner || !repoPattern.MatchString(name) {
		return "", fmt.Errorf("%q is not a repository of %s", repo, g.Owner)
	}

	return owner + "/" + name, nil
}

// reviews reads the review labels, and the last comment of each review.
func (g GitHub) reviews(
	ctx context.Context,
	base string,
	pr *PR,
) error {
	commentPages, err := pages[[]issueComment](
		ctx,
		g,
		base+"/issues/"+strconv.Itoa(pr.Number)+"/comments?per_page=100",
	)
	if err != nil {
		return err
	}

	for _, label := range pr.Labels {
		switch label {
		case StandardsLabel:
			pr.Standards.Labelled = true
		case CodeLabel:
			pr.Code.Labelled = true
		}
	}

	for _, c := range slices.Concat(commentPages...) {
		m := reviewPattern.FindStringSubmatch(c.Body)
		if m == nil {
			continue
		}
		review := &pr.Code
		if strings.EqualFold(m[1], "standards") {
			review = &pr.Standards
		}
		review.Comment = c.URL
		review.Summary, _, _ = strings.Cut(strings.TrimSpace(c.Body), "\n")
		review.NamesHead = false
		for _, sha := range shaPattern.FindAllString(c.Body, -1) {
			if strings.HasPrefix(pr.Head, sha) {
				review.NamesHead = true
			}
		}
	}

	return nil
}

// checks reads the check runs and the commit statuses of the head.
func (g GitHub) checks(
	ctx context.Context,
	base string,
	pr *PR,
) error {
	runPages, err := pages[checkRunPage](
		ctx,
		g,
		base+"/commits/"+pr.Head+"/check-runs?per_page=100",
	)
	if err != nil {
		return err
	}
	statusPages, err := pages[statusPage](ctx, g, base+"/commits/"+pr.Head+"/status?per_page=100")
	if err != nil {
		return err
	}

	pr.Checks = []Check{}
	failed, pending := false, false
	for _, page := range runPages {
		for _, r := range page.CheckRuns {
			pr.Checks = append(
				pr.Checks,
				Check{Name: r.Name, Status: r.Status, Conclusion: r.Conclusion, URL: r.URL},
			)
			switch {
			case r.Status != "completed":
				pending = true
			case r.Conclusion != "success" && r.Conclusion != "skipped" && r.Conclusion != "neutral":
				failed = true
			}
		}
	}
	for _, page := range statusPages {
		for _, st := range page.Statuses {
			pr.Checks = append(pr.Checks, Check{Name: st.Context, Status: st.State, URL: st.URL})
			switch st.State {
			case "pending":
				pending = true
			case "failure", "error":
				failed = true
			}
		}
	}

	switch {
	case failed:
		pr.ChecksState = "failure"
	case pending:
		pr.ChecksState = "pending"
	case len(pr.Checks) == 0:
		pr.ChecksState = "none"
	default:
		pr.ChecksState = "success"
	}

	return nil
}

// pages runs gh api on a path that has pages, and returns each page.
func pages[T any](
	ctx context.Context,
	g GitHub,
	path string,
) ([]T, error) {
	var out []T
	if err := g.run(ctx, path, &out, "--paginate", "--slurp"); err != nil {
		return nil, err
	}

	return out, nil
}

// run runs gh api with flags on a path and decodes its answer into out.
func (g GitHub) run(
	ctx context.Context,
	path string,
	out any,
	flags ...string,
) error {
	res, err := g.Runner.Run(ctx, command.Command{
		Name: "gh",
		Args: append(append([]string{"api"}, flags...), path),
	})
	if err != nil {
		return fmt.Errorf("gh api %s: %w", path, err)
	}
	if err := json.Unmarshal(res.Stdout, out); err != nil {
		return fmt.Errorf("gh api %s: decode: %w", path, err)
	}

	return nil
}
