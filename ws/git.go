package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// capture ejecuta name en dir ("" = actual) y devuelve stdout. Sin prompts interactivos.
func capture(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), fmt.Errorf("%s %s: %s", name, strings.Join(args, " "), msg)
	}
	return out.String(), nil
}

func git(dir string, args ...string) (string, error) { return capture(dir, "git", args...) }

// lines parte una salida de git en líneas (nil si está vacía).
func lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
