package git

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Exec runs name in dir ("" = current directory) and returns stdout. Never prompts.
func Exec(dir, name string, args ...string) (string, error) {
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

// Run runs git in dir.
func Run(dir string, args ...string) (string, error) { return Exec(dir, "git", args...) }

// Lines splits command output into lines (nil when empty).
func Lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
