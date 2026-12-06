package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

//go:embed templates/CLAUDE.md
var claudeTemplate string

type initStep struct {
	Repo   string `json:"repo"`
	Cloned bool   `json:"cloned"`
	Note   string `json:"note,omitempty"`
}

// cmdInit: clona lo que falte, prepara .secrets/ y branches/, .gitignore, CLAUDE.md y el bloqueo.
func cmdInit(args []string) error {
	_, o, err := parseCmd("init", "init", args, false)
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
				return failf("%s existe pero no es un repo git; muévelo o bórralo", r.Name)
			}
			if _, err := git(w.Root, "clone", "-q", "--", r.URL, dir); err != nil {
				return failf("clonar %s: %v", r.Name, err)
			}
			st.Cloned = true
		}
		if err := os.MkdirAll(filepath.Join(secrets, r.Name), 0o700); err != nil {
			return err
		}
		// bloqueo de secrets del checkout; si el repo ya tiene settings propios, no se toca
		local := filepath.Join(dir, ".claude", "settings.local.json")
		if data, err := os.ReadFile(local); err == nil && !strings.Contains(string(data), "/.secrets\"") {
			st.Note = "ya tenía settings.local.json propio: no lo toco; añade el bloqueo de secrets a mano"
		} else {
			if err := writeSettings(local, w.Root, nil); err != nil {
				return err
			}
			if err := appendLine(filepath.Join(dir, ".git", "info", "exclude"), "/.claude/settings.local.json"); err != nil {
				return err
			}
		}
		if err := linkSecrets(w.Root, dir); err != nil {
			return failf("secrets de %s: %v", r.Name, err)
		}
		if err := appendLine(filepath.Join(w.Root, ".gitignore"), "/"+r.Name+"/"); err != nil {
			return err
		}
		steps = append(steps, st)
	}
	for _, l := range []string{"/.secrets/", "/branches/"} {
		if err := appendLine(filepath.Join(w.Root, ".gitignore"), l); err != nil {
			return err
		}
	}

	claude := filepath.Join(w.Root, "CLAUDE.md")
	created := false
	if _, err := os.Stat(claude); os.IsNotExist(err) {
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\nRepos (cada uno con su propio git):\n\n", filepath.Base(w.Root))
		for _, r := range w.Repos {
			fmt.Fprintf(&b, "- `%s/` — TODO: qué es\n", r.Name)
		}
		b.WriteString("\n" + claudeTemplate)
		if err := os.WriteFile(claude, []byte(b.String()), 0o644); err != nil {
			return err
		}
		created = true
	}

	return emit(o, map[string]any{"root": w.Root, "repos": steps, "claude_md_created": created}, func(out io.Writer) {
		for _, s := range steps {
			how := "ya estaba clonado"
			if s.Cloned {
				how = "clonado"
			}
			fmt.Fprintf(out, "%s: %s\n", s.Repo, how)
			if s.Note != "" {
				fmt.Fprintf(out, "  aviso: %s\n", s.Note)
			}
		}
		if created {
			fmt.Fprintln(out, "CLAUDE.md creado: completa los TODO")
		}
		fmt.Fprintf(out, "Siguiente: copia los secrets en %s/<repo>/ (el tool no los lee).\n", secrets)
	})
}
