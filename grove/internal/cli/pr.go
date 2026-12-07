package cli

import (
	"encoding/json"
	"io"
	"path/filepath"
	"strings"

	"grove/internal/git"
	"grove/internal/msg"
)

type prStep struct {
	Repo   string `json:"repo"`
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
	Result string `json:"result"` // created | existing | dry_run
	Body   string `json:"body,omitempty"`
}

// buildPRBody builds the body of the PR for self: it links every PR of the change and states the
// merge order. urls may be incomplete; missing entries are shown as pending.
func buildPRBody(self string, order []string, urls map[string]string) string {
	var b strings.Builder
	b.WriteString(msg.T("pr.body_intro"))
	for i, n := range order {
		u := urls[n]
		if u == "" {
			u = msg.T("pr.body_pending")
		}
		b.WriteString(msg.T("pr.body_item", i+1, n, u))
		if n == self {
			b.WriteString(msg.T("pr.body_this"))
		}
		b.WriteString("\n")
	}
	b.WriteString(msg.T("pr.body_outro"))
	b.WriteString(msg.T("pr.body_footer"))
	return b.String()
}

// findOrCreatePR reuses the open PR for the branch in wt, or creates one.
func findOrCreatePR(wt, branch, title, body string) (string, bool, error) {
	out, err := git.Exec(wt, "gh", "pr", "list", "--head", branch, "--state", "open", "--json", "url")
	if err != nil {
		return "", false, err
	}
	var prs []struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return "", false, msg.Err("err.gh_response", err)
	}
	if len(prs) > 0 {
		return prs[0].URL, false, nil
	}
	out, err = git.Exec(wt, "gh", "pr", "create", "--head", branch, "--title", title, "--body", body)
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(out), true, nil // gh prints the PR URL
}

// cmdPR opens one PR per repo, in grove.toml order (= merge order). It first creates or finds all
// of them, then writes the links to all of them into each body. With --dry-run it only prints titles and bodies.
func cmdPR(args []string) error {
	pos, o, err := parseCmd("pr", "usage.pr", args, true)
	if err != nil {
		return err
	}
	branch, err := branchArg(pos, "usage.pr")
	if err != nil {
		return err
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	repos, _, err := w.BranchRepos(bdir)
	if err != nil {
		return failf("err.no_branch", branch, bdir, err)
	}
	if len(repos) == 0 {
		return failf("err.pr_no_repos", branch)
	}
	order := make([]string, len(repos))
	for i, r := range repos {
		order[i] = r.Name
	}

	urls := map[string]string{}
	steps := []prStep{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		subject, err := git.Run(wt, "log", "-1", "--format=%s")
		if err != nil {
			return failf("err.repo", r.Name, err)
		}
		step := prStep{Repo: r.Name, Title: strings.TrimSpace(subject)}
		if o.dry {
			step.Result = "dry_run"
		} else {
			url, created, err := findOrCreatePR(wt, branch, step.Title, buildPRBody(r.Name, order, urls))
			if err != nil {
				return failf("err.pr_create", r.Name, prList(steps), err)
			}
			step.URL, step.Result = url, "existing"
			if created {
				step.Result = "created"
			}
			urls[r.Name] = url
		}
		steps = append(steps, step)
	}

	// second pass: every PR links to all of them, in merge order
	for i := range steps {
		if o.dry {
			steps[i].Body = buildPRBody(steps[i].Repo, order, urls)
			continue
		}
		wt := filepath.Join(bdir, steps[i].Repo)
		body := buildPRBody(steps[i].Repo, order, urls)
		if _, err := git.Exec(wt, "gh", "pr", "edit", steps[i].URL, "--body", body); err != nil {
			return failf("err.pr_edit", steps[i].Repo, err)
		}
	}

	return emit(o, map[string]any{"branch": branch, "merge_order": order, "prs": steps}, func(out io.Writer) {
		line(out, "out.pr_order", strings.Join(order, " → "))
		for _, s := range steps {
			switch s.Result {
			case "created":
				line(out, "out.pr_created", s.Repo, s.URL)
			case "existing":
				line(out, "out.pr_existing", s.Repo, s.URL)
			default:
				line(out, "out.pr_dry_run", s.Repo)
				line(out, "out.pr_title", s.Title)
				line(out, "out.pr_body")
				for _, l := range strings.Split(strings.TrimRight(s.Body, "\n"), "\n") {
					io.WriteString(out, "    "+l+"\n")
				}
			}
		}
	})
}

func prList(steps []prStep) string {
	names := []string{}
	for _, s := range steps {
		if s.URL != "" {
			names = append(names, s.Repo)
		}
	}
	if len(names) == 0 {
		return msg.T("out.none")
	}
	return strings.Join(names, ", ")
}
