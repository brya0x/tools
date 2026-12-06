package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// installSteps decide qué instalar mirando los archivos del repo. No ejecuta nada.
func installSteps(dir string) [][]string {
	has := func(f string) bool {
		_, err := os.Stat(filepath.Join(dir, f))
		return err == nil
	}
	var steps [][]string
	if has("go.mod") {
		steps = append(steps, []string{"go", "mod", "download"})
	}
	if has("package.json") {
		switch {
		case has("pnpm-lock.yaml"):
			steps = append(steps, []string{"pnpm", "install", "--frozen-lockfile"})
		case has("yarn.lock"):
			steps = append(steps, []string{"yarn", "install", "--frozen-lockfile"})
		case has("package-lock.json"):
			steps = append(steps, []string{"npm", "ci"})
		default:
			steps = append(steps, []string{"npm", "install"})
		}
	}
	if has("composer.json") {
		steps = append(steps, []string{"composer", "install"})
	}
	return steps
}

// runTool ejecuta argv en dir; su salida va a stderr para no ensuciar --json.
func runTool(dir string, argv ...string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

type installStep struct {
	Repo    string `json:"repo"`
	Command string `json:"command,omitempty"`
	Result  string `json:"result"`
}

// cmdInstall instala las dependencias de cada worktree de la rama. Ojo: npm/composer ejecutan
// scripts del repo; es lo que se pide al usar este comando.
func cmdInstall(args []string) error {
	pos, o, err := parseCmd("install", "install <rama>", args, true)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("uso: ws install <rama> [--dry-run]")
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
	steps := []installStep{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		plan := installSteps(wt)
		if len(plan) == 0 {
			steps = append(steps, installStep{Repo: r.Name, Result: "sin paso de instalación detectado"})
			continue
		}
		for _, argv := range plan {
			cmdline := strings.Join(argv, " ")
			if o.dry {
				steps = append(steps, installStep{Repo: r.Name, Command: cmdline, Result: "simulado"})
				continue
			}
			if err := runTool(wt, argv...); err != nil {
				return failf("%s: `%s` falló: %v", r.Name, cmdline, err)
			}
			steps = append(steps, installStep{Repo: r.Name, Command: cmdline, Result: "ok"})
		}
	}
	return emit(o, map[string]any{"branch": branch, "steps": steps}, func(out io.Writer) {
		for _, s := range steps {
			if s.Command == "" {
				fmt.Fprintf(out, "%s: %s\n", s.Repo, s.Result)
				continue
			}
			fmt.Fprintf(out, "%s: `%s` %s\n", s.Repo, s.Command, s.Result)
		}
	})
}

// cmdPublish es un STUB: el mecanismo de publicación de la librería (npm privado, GitHub Packages
// u otro) no está decidido. Falla a propósito con código 3. Cuando se decida, sustituir el cuerpo.
func cmdPublish(args []string) error {
	pos, _, err := parseCmd("publish", "publish <repo>", args, true)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("uso: ws publish <repo>")
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	if _, ok := w.find(pos[0]); !ok {
		return failf("no hay repo %q en repos.txt", pos[0])
	}
	return &cliErr{exitNotImpl, "not_implemented", fmt.Sprintf(
		"publish %s: sin implementar. El mecanismo de publicación (npm privado, GitHub Packages u otro) no está decidido. No se ha publicado nada.",
		pos[0])}
}
