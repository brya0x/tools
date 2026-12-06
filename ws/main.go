// ws: workspace multi-repo. Carpeta con repos.txt, repos clonados y carpetas de rama
// (branches/<rama>/) con un git worktree por repo. Sustituye a ws.sh. Solo stdlib.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
)

// Códigos de salida: 0 ok, 1 fallo, 2 uso, 3 sin implementar.
const (
	exitFail    = 1
	exitUsage   = 2
	exitNotImpl = 3
)

// cliErr es un error con código de salida y un código legible para --json.
type cliErr struct {
	exit int
	code string
	msg  string
}

func (e *cliErr) Error() string { return e.msg }

func failf(format string, a ...any) error {
	return &cliErr{exitFail, "error", fmt.Sprintf(format, a...)}
}

func usagef(format string, a ...any) error {
	return &cliErr{exitUsage, "usage", fmt.Sprintf(format, a...)}
}

// errHelp indica que --help ya se mostró; no es un fallo.
var errHelp = errors.New("ayuda mostrada")

// cmdOpts son los flags comunes de los subcomandos.
type cmdOpts struct {
	json bool
	dry  bool
}

type command struct {
	summary string
	run     func(args []string) error
}

var commands = map[string]command{
	"init":         {"clona los repos de repos.txt y prepara .secrets/, branches/, .gitignore y CLAUDE.md", cmdInit},
	"branch":       {"crea branches/<rama>/ con un worktree por repo (rama nueva, local o de origin)", cmdBranch},
	"rm":           {"quita los worktrees de una rama y borra su carpeta (sin forzar nada)", cmdRm},
	"status":       {"rama, cambios sin commit, commits sin subir y PR por repo", cmdStatus},
	"push":         {"sube la rama a origin en cada repo (git push -u)", cmdPush},
	"pr":           {"abre un PR por repo, enlazados entre sí y con orden de merge", cmdPR},
	"install":      {"instala las dependencias de cada repo de la rama (go, npm, pnpm, yarn, composer)", cmdInstall},
	"publish":      {"publica una librería (STUB: mecanismo de publicación sin decidir)", cmdPublish},
	"link-secrets": {"enlaza secrets en un worktree (hook SessionStart: lee cwd del stdin; siempre exit 0)", cmdLinkSecrets},
}

func main() {
	args := os.Args[1:]
	err := dispatch(args)
	if err == nil {
		return
	}
	var ce *cliErr
	if !errors.As(err, &ce) {
		ce = &cliErr{exitFail, "error", err.Error()}
	}
	if wantsJSON(args) {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"error": map[string]any{"code": ce.code, "message": ce.msg}})
	} else {
		fmt.Fprintln(os.Stderr, "ws: "+ce.msg)
	}
	os.Exit(ce.exit)
}

func dispatch(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printTop(os.Stdout)
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return usagef("comando desconocido %q (mira: ws --help)", args[0])
	}
	if err := cmd.run(args[1:]); err != nil && !errors.Is(err, errHelp) {
		return err
	}
	return nil
}

func printTop(w io.Writer) {
	fmt.Fprint(w, "uso: ws <comando> [argumentos] [--json]\n\ncomandos:\n")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(w, "  %-8s %s\n", n, commands[n].summary)
	}
	fmt.Fprint(w, "\nws <comando> --help muestra los flags. --json da salida para máquinas (también en errores).\n")
	fmt.Fprint(w, "Códigos de salida: 0 ok, 1 fallo, 2 uso, 3 sin implementar.\n")
}

func wantsJSON(args []string) bool {
	for _, a := range args {
		if a == "--json" {
			return true
		}
	}
	return false
}

// parseCmd lee los flags de un subcomando. Acepta flags antes o después de los posicionales.
func parseCmd(name, usage string, args []string, dryRun bool) ([]string, cmdOpts, error) {
	var o cmdOpts
	fset := flag.NewFlagSet(name, flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	fset.BoolVar(&o.json, "json", false, "salida JSON (para agentes)")
	if dryRun {
		fset.BoolVar(&o.dry, "dry-run", false, "muestra lo que haría, sin hacerlo")
	}
	var pos []string
	for {
		if err := fset.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprintf(os.Stdout, "uso: ws %s\n\n", usage)
				fset.SetOutput(os.Stdout)
				fset.PrintDefaults()
				return nil, o, errHelp
			}
			return nil, o, usagef("%v (mira: ws %s --help)", err, name)
		}
		rest := fset.Args()
		if len(rest) == 0 {
			return pos, o, nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

// emit escribe el resultado: JSON si se pidió, si no el texto de la función text.
func emit(o cmdOpts, v any, text func(w io.Writer)) error {
	if o.json {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	text(os.Stdout)
	return nil
}

// openHere abre el workspace que contiene el directorio actual.
func openHere() (*workspace, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return openWorkspace(wd)
}
