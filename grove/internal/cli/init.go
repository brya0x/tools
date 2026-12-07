package cli

import (
	_ "embed"
	"io"
	"os"
	"path/filepath"
	"strings"

	"grove/internal/msg"
	"grove/internal/workspace"
)

//go:embed templates/CLAUDE.md
var claudeTemplate string

// cmdInit writes grove.toml (converting repos.txt if that is what the workspace has), then sets up
// .secrets/<repo>/, branches/, .gitignore and CLAUDE.md. It clones nothing: `grove branch` does.
func cmdInit(args []string) error {
	_, o, err := parseCmd("init", "usage.init", args, false)
	if err != nil {
		return err
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	root, config, err := workspace.InitConfig(wd)
	if err != nil {
		return err
	}
	w, err := workspace.Open(root) // also validates grove.toml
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
	names := []string{}
	for _, r := range w.Repos {
		if err := os.MkdirAll(filepath.Join(secrets, r.Name), 0o700); err != nil {
			return err
		}
		names = append(names, r.Name)
	}
	gitignore := filepath.Join(w.Root, ".gitignore")
	if err := dropOldRepoLines(gitignore, w); err != nil {
		return err
	}
	for _, l := range []string{"/.secrets/", "/branches/"} {
		if err := workspace.AppendLine(gitignore, l); err != nil {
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

	trusted, terr := workspace.TrustFolder(w.Root)
	res := map[string]any{"root": w.Root, "config": config, "repos": names, "claude_md_created": created, "trusted": trusted}
	if terr != nil {
		res["trust_warning"] = terr.Error()
	}
	return emit(o, res, func(out io.Writer) {
		switch config {
		case "converted":
			line(out, "out.init_converted")
		case "created":
			line(out, "out.init_config_created")
		}
		for _, n := range names {
			line(out, "out.init_repo", n)
		}
		if created {
			line(out, "out.init_claude_md")
		}
		if terr != nil {
			line(out, "out.trust_warning", terr)
		}
		line(out, "out.init_next", secrets)
	})
}

// dropOldRepoLines removes the "/<repo>/" lines older versions wrote to .gitignore for root
// checkouts, but only for repos whose root folder no longer exists.
func dropOldRepoLines(gitignore string, w *workspace.Workspace) error {
	data, err := os.ReadFile(gitignore)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	old := map[string]bool{}
	for _, r := range w.Repos {
		if _, err := os.Stat(filepath.Join(w.Root, r.Name)); os.IsNotExist(err) {
			old["/"+r.Name+"/"] = true
		}
	}
	lines := strings.Split(string(data), "\n")
	kept := lines[:0]
	for _, l := range lines {
		if !old[l] {
			kept = append(kept, l)
		}
	}
	if len(kept) == len(lines) {
		return nil
	}
	return os.WriteFile(gitignore, []byte(strings.Join(kept, "\n")), 0o644)
}
