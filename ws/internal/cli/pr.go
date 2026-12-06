package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"ws/internal/git"
	"ws/internal/workspace"
)

type prStep struct {
	Repo   string `json:"repo"`
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
	Result string `json:"result"` // created | existing | dry_run
	Body   string `json:"body,omitempty"`
}

// buildPRBody builds the body of the PR for self: it links every PR of the change and states the
// merge order. urls may be incomplete; missing entries are shown as "(pending)".
func buildPRBody(self string, order []string, urls map[string]string) string {
	var b strings.Builder
	b.WriteString("Change spanning several repos: one PR per repo. Merge order (each one after the previous ones):\n\n")
	for i, n := range order {
		u := urls[n]
		if u == "" {
			u = "(pending)"
		}
		fmt.Fprintf(&b, "%d. %s — %s", i+1, n, u)
		if n == self {
			b.WriteString("  ← this PR")
		}
		b.WriteString("\n")
	}
	b.WriteString("\nIf an earlier PR is not in main yet, this one may depend on changes that do not exist there yet.\n")
	b.WriteString("\n🤖 Generated with [Claude Code](https://claude.com/claude-code)\n")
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
		return "", false, fmt.Errorf("unexpected gh response: %w", err)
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

// cmdPR opens one PR per repo, in repos.txt order (= merge order). It first creates or finds all
// of them, then writes the links to all of them into each body. With --dry-run it only prints titles and bodies.
func cmdPR(args []string) error {
	pos, o, err := parseCmd("pr", "pr <branch>", args, true)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("usage: ws pr <branch> [--dry-run]")
	}
	branch := pos[0]
	if err := workspace.ValidBranch(branch); err != nil {
		return usagef("branch %q: %v", branch, err)
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	repos, _, err := w.BranchRepos(bdir)
	if err != nil {
		return failf("no branch %s (folder %s): %v", branch, bdir, err)
	}
	if len(repos) == 0 {
		return failf("branch %s has no repos", branch)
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
			return failf("%s: %v", r.Name, err)
		}
		step := prStep{Repo: r.Name, Title: strings.TrimSpace(subject)}
		if o.dry {
			step.Result = "dry_run"
		} else {
			url, created, err := findOrCreatePR(wt, branch, step.Title, buildPRBody(r.Name, order, urls))
			if err != nil {
				return failf("PR for %s failed (already created: %s): %v (is the branch pushed? run ws push)", r.Name, prList(steps), err)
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
			return failf("editing the body of the PR for %s: %v", steps[i].Repo, err)
		}
	}

	return emit(o, map[string]any{"branch": branch, "merge_order": order, "prs": steps}, func(out io.Writer) {
		fmt.Fprintf(out, "merge order: %s\n", strings.Join(order, " → "))
		for _, s := range steps {
			fmt.Fprintf(out, "%s: %s", s.Repo, strings.ReplaceAll(s.Result, "_", " "))
			if s.URL != "" {
				fmt.Fprintf(out, " %s", s.URL)
			}
			fmt.Fprintln(out)
			if o.dry {
				fmt.Fprintf(out, "  title: %s\n  body:\n", s.Title)
				for _, l := range strings.Split(strings.TrimRight(s.Body, "\n"), "\n") {
					fmt.Fprintf(out, "    %s\n", l)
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
		return "none"
	}
	return strings.Join(names, ", ")
}
