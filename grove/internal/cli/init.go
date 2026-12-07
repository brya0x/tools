package cli

import (
	_ "embed"
	"io"
	"os"
	"path/filepath"
	"strings"

	"grove/internal/git"
	"grove/internal/msg"
	"grove/internal/workspace"
)

//go:embed templates/CLAUDE.md
var claudeTemplate string

type initStep struct {
	Repo   string `json:"repo"`
	Cloned bool   `json:"cloned"`
	Note   string `json:"note,omitempty"`
}

// cmdInit clones missing repos and sets up .secrets/, branches/, .gitignore, CLAUDE.md and the lock.
func cmdInit(args []string) error {
	_, o, err := parseCmd("init", "usage.init", args, false)
	if err != nil {
		return err
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(w.Root, "branches"), 0o755); err != nil {
		return err
	}
	secrets := filepath.Join(w.Root, ".secrets")
	if err := os.MkdirAll(secrets, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(secrets, 0o700); err != nil {
		return err
	}

	steps := []initStep{}
	for _, r := range w.Repos {
		st := initStep{Repo: r.Name}
		dir := filepath.Join(w.Root, r.Name)
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			if _, err := os.Stat(dir); err == nil {
				return failf("err.not_git_repo", r.Name)
			}
			if _, err := git.Run(w.Root, "clone", "-q", "--", r.URL, dir); err != nil {
				return failf("err.clone", r.Name, err)
			}
			st.Cloned = true
		}
		if err := os.MkdirAll(filepath.Join(secrets, r.Name), 0o700); err != nil {
			return err
		}
		// lock for the checkout; a repo's own settings.local.json is left alone
		local := filepath.Join(dir, ".claude", "settings.local.json")
		if data, err := os.ReadFile(local); err == nil && !strings.Contains(string(data), "/.secrets\"") {
			st.Note = msg.T("out.init_own_settings")
		} else {
			if err := workspace.WriteSettings(local, w.Root, []string{dir}, nil); err != nil {
				return err
			}
			if err := workspace.AppendLine(filepath.Join(dir, ".git", "info", "exclude"), "/.claude/settings.local.json"); err != nil {
				return err
			}
		}
		if err := workspace.LinkSecrets(dir); err != nil {
			return failf("err.secrets", r.Name, err)
		}
		if err := workspace.AppendLine(filepath.Join(w.Root, ".gitignore"), "/"+r.Name+"/"); err != nil {
			return err
		}
		steps = append(steps, st)
	}
	for _, l := range []string{"/.secrets/", "/branches/"} {
		if err := workspace.AppendLine(filepath.Join(w.Root, ".gitignore"), l); err != nil {
			return err
		}
	}

	claude := filepath.Join(w.Root, "CLAUDE.md")
	created := false
	if _, err := os.Stat(claude); os.IsNotExist(err) {
		var b strings.Builder
		b.WriteString(msg.T("out.claude_md_header", filepath.Base(w.Root)))
		for _, r := range w.Repos {
			b.WriteString(msg.T("out.claude_md_repo", r.Name))
		}
		b.WriteString("\n" + claudeTemplate)
		if err := os.WriteFile(claude, []byte(b.String()), 0o644); err != nil {
			return err
		}
		created = true
	}

	return emit(o, map[string]any{"root": w.Root, "repos": steps, "claude_md_created": created}, func(out io.Writer) {
		for _, s := range steps {
			if s.Cloned {
				line(out, "out.init_cloned", s.Repo)
			} else {
				line(out, "out.init_existing", s.Repo)
			}
			if s.Note != "" {
				line(out, "out.warning", s.Note)
			}
		}
		if created {
			line(out, "out.init_claude_md")
		}
		line(out, "out.init_next", secrets)
	})
}
