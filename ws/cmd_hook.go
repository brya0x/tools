package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// cmdLinkSecrets enlaza los secrets en un worktree creado por la app. Pensado como hook SessionStart:
// lee el "cwd" del JSON de stdin (en la app CLAUDE_PROJECT_DIR es el repo principal, no el worktree).
// Siempre sale con 0: un hook que falla no debe bloquear la sesión; los errores van a stderr.
// Uso manual: ws link-secrets [carpeta]
func cmdLinkSecrets(args []string) error {
	dir := ""
	if len(args) > 0 {
		dir = args[0]
	} else {
		var in struct {
			Cwd string `json:"cwd"`
		}
		if data, err := io.ReadAll(os.Stdin); err == nil {
			_ = json.Unmarshal(data, &in)
		}
		dir = in.Cwd
	}
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	if err := linkSecrets(dir); err != nil {
		fmt.Fprintf(os.Stderr, "ws link-secrets: %s: %v\n", dir, err)
	}
	return nil
}
