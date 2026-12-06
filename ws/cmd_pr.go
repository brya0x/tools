package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

type prStep struct {
	Repo   string `json:"repo"`
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
	Result string `json:"result"` // creado | ya existía | simulado
	Body   string `json:"body,omitempty"`
}

// buildPRBody arma el cuerpo del PR de self: enlaza todos los PR del cambio y dice el orden de merge.
// urls puede estar incompleto; lo que falte sale como "(pendiente)".
func buildPRBody(self string, order []string, urls map[string]string) string {
	var b strings.Builder
	b.WriteString("Cambio en varios repos: un PR por repo. Orden de merge (cada uno después de los anteriores):\n\n")
	for i, n := range order {
		u := urls[n]
		if u == "" {
			u = "(pendiente)"
		}
		fmt.Fprintf(&b, "%d. %s — %s", i+1, n, u)
		if n == self {
			b.WriteString("  ← este PR")
		}
		b.WriteString("\n")
	}
	b.WriteString("\nSi un PR anterior aún no está en main, este puede depender de cambios que todavía no existen.\n")
	b.WriteString("\n🤖 Generated with [Claude Code](https://claude.com/claude-code)\n")
	return b.String()
}

// findOrCreatePR reutiliza el PR abierto de la rama en wt, o lo crea.
func findOrCreatePR(wt, branch, title, body string) (string, bool, error) {
	out, err := capture(wt, "gh", "pr", "list", "--head", branch, "--state", "open", "--json", "url")
	if err != nil {
		return "", false, err
	}
	var prs []struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return "", false, fmt.Errorf("respuesta de gh inesperada: %w", err)
	}
	if len(prs) > 0 {
		return prs[0].URL, false, nil
	}
	out, err = capture(wt, "gh", "pr", "create", "--head", branch, "--title", title, "--body", body)
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(out), true, nil // gh imprime la URL del PR
}

// cmdPR: un PR por repo, en orden de repos.txt (= orden de merge). Primero crea/localiza todos,
// luego pone en cada cuerpo los enlaces a todos. Con --dry-run solo muestra títulos y cuerpos.
func cmdPR(args []string) error {
	pos, o, err := parseCmd("pr", "pr <rama>", args, true)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("uso: ws pr <rama> [--dry-run]")
	}
	branch := pos[0]
	if err := validBranch(branch); err != nil {
		return usagef("rama %q: %v", branch, err)
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := branchDir(w, branch)
	repos, _, err := w.branchRepos(bdir)
	if err != nil {
		return failf("no existe la rama %s (carpeta %s): %v", branch, bdir, err)
	}
	if len(repos) == 0 {
		return failf("la rama %s no tiene repos", branch)
	}
	order := make([]string, len(repos))
	for i, r := range repos {
		order[i] = r.Name
	}

	urls := map[string]string{}
	steps := []prStep{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		subject, err := git(wt, "log", "-1", "--format=%s")
		if err != nil {
			return failf("%s: %v", r.Name, err)
		}
		step := prStep{Repo: r.Name, Title: strings.TrimSpace(subject)}
		if o.dry {
			step.Result = "simulado"
		} else {
			url, created, err := findOrCreatePR(wt, branch, step.Title, buildPRBody(r.Name, order, urls))
			if err != nil {
				return failf("PR de %s falló (ya creados: %s): %v (¿está la rama subida? ejecuta ws push)", r.Name, prList(steps), err)
			}
			step.URL, step.Result = url, "ya existía"
			if created {
				step.Result = "creado"
			}
			urls[r.Name] = url
		}
		steps = append(steps, step)
	}

	// segunda pasada: cada PR enlaza a todos, con el orden de merge
	for i := range steps {
		if o.dry {
			steps[i].Body = buildPRBody(steps[i].Repo, order, urls)
			continue
		}
		wt := filepath.Join(bdir, steps[i].Repo)
		body := buildPRBody(steps[i].Repo, order, urls)
		if _, err := capture(wt, "gh", "pr", "edit", steps[i].URL, "--body", body); err != nil {
			return failf("editar el cuerpo del PR de %s: %v", steps[i].Repo, err)
		}
	}

	return emit(o, map[string]any{"branch": branch, "merge_order": order, "prs": steps}, func(out io.Writer) {
		fmt.Fprintf(out, "orden de merge: %s\n", strings.Join(order, " → "))
		for _, s := range steps {
			u := s.URL
			if u == "" {
				u = "(sin crear: simulación)"
			}
			fmt.Fprintf(out, "%s: %s %s\n", s.Repo, s.Result, u)
			if o.dry {
				fmt.Fprintf(out, "  título: %s\n  cuerpo:\n", s.Title)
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
		return "ninguno"
	}
	return strings.Join(names, ", ")
}
