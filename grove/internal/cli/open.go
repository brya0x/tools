package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"grove/internal/msg"
	"grove/internal/workspace"
)

// spacePlaceholder stands for the id of the workspace's space in the calls of a dry run: it is only
// known after space.new, and then it is looked up by name with `herdr-app ls`.
const spacePlaceholder = "{space_id}"

// herdrCall is one `herdr-app do <command> <args>` call.
type herdrCall struct {
	Command string         `json:"command"`
	Args    map[string]any `json:"args"`
	Reply   map[string]any `json:"reply,omitempty"`
}

// herdrSpace is one space of `herdr-app ls`.
type herdrSpace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Tabs []struct {
		Name string `json:"name"`
	} `json:"tabs"`
}

// herdrApp finds herdr-app on PATH, else in ~/.local/bin.
func herdrApp() (string, error) {
	if p, err := exec.LookPath("herdr-app"); err == nil {
		return p, nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".local", "bin", "herdr-app")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", failf("err.herdr_missing")
}

// herdrSpaces lists the spaces of the open window. It only reads.
func herdrSpaces(bin string) ([]herdrSpace, error) {
	out, err := exec.Command(bin, "ls").Output()
	if err != nil {
		return nil, msg.Err("err.herdr_failed", "ls", err)
	}
	var r struct {
		Spaces []herdrSpace `json:"spaces"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, msg.Err("err.herdr_reply", "ls", err)
	}
	return r.Spaces, nil
}

// findSpace returns the space with the given name, if any.
func findSpace(spaces []herdrSpace, name string) (herdrSpace, bool) {
	for _, s := range spaces {
		if s.Name == name {
			return s, true
		}
	}
	return herdrSpace{}, false
}

// openCalls plans `grove open <branch>`. The workspace has one space (herdr.space, {name} = the
// workspace name). Created with it: its main tab, in the workspace folder. Each branch gets one tab,
// named after the branch, in its folder, running herdr.argv if set (a claude there gets --name <branch>). A tab that already exists is not added again.
func openCalls(w *workspace.Workspace, branch string, spaces []herdrSpace) (name string, calls []herdrCall) {
	name = strings.ReplaceAll(w.Herdr.Space, "{name}", w.Name)
	ref := spacePlaceholder
	if s, ok := findSpace(spaces, name); ok {
		ref = s.ID
		for _, t := range s.Tabs {
			if t.Name == branch {
				return name, nil
			}
		}
	} else {
		calls = append(calls, herdrCall{Command: "space.new", Args: map[string]any{"name": name, "folder": w.Root, "tab": w.Herdr.Main}})
	}
	args := map[string]any{"name": branch, "space": ref, "folder": w.BranchDir(branch)}
	if len(w.Herdr.Argv) > 0 {
		args["argv"] = withSessionName(w.Herdr.Argv, branch)
	}
	return name, append(calls, herdrCall{Command: "tab.new", Args: args})
}

// withSessionName makes a claude session in a branch tab carry the tab's name: `claude -n <branch>`
// (`--name` is claude's display name for the session). argv is copied, never changed. Other programs,
// and a claude that already has -n/--name, are left alone.
func withSessionName(argv []string, branch string) []string {
	if len(argv) == 0 || filepath.Base(argv[0]) != "claude" {
		return argv
	}
	for _, a := range argv {
		if a == "-n" || a == "--name" || strings.HasPrefix(a, "--name=") || strings.HasPrefix(a, "-n=") {
			return argv
		}
	}
	return append(append([]string{}, argv...), "--name", branch)
}

// callHerdr runs one call and stores its reply. Herdr prints {"error": ...} and exits 1 on failure.
func callHerdr(bin string, c *herdrCall) error {
	args, err := json.Marshal(c.Args)
	if err != nil {
		return err
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(bin, "do", c.Command, string(args))
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if err := json.Unmarshal(stdout.Bytes(), &c.Reply); err != nil && runErr == nil {
		return msg.Err("err.herdr_reply", "do "+c.Command, err)
	}
	if runErr != nil {
		if e, ok := c.Reply["error"].(string); ok {
			return msg.Err("err.herdr_failed", "do "+c.Command, e)
		}
		return msg.Err("err.herdr_failed", "do "+c.Command, strings.TrimSpace(stderr.String()+" "+runErr.Error()))
	}
	return nil
}

// cmdOpen opens a branch in the workspace's Herdr space: creates the space if missing, then adds the
// branch's tab. With --dry-run it reads the spaces (herdr-app ls) and prints the calls; it runs no `do`.
func cmdOpen(args []string) error {
	pos, o, err := parseCmd("open", "usage.open", args, true)
	if err != nil {
		return err
	}
	branch, err := branchArg(pos, "usage.open")
	if err != nil {
		return err
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	if _, err := os.Stat(bdir); err != nil {
		return failf("err.no_branch_dir", branch, bdir)
	}
	bin, err := herdrApp()
	if err != nil {
		return err
	}
	spaces, err := herdrSpaces(bin)
	if err != nil {
		return err
	}
	name, calls := openCalls(w, branch, spaces)
	if !o.dry {
		for i := range calls {
			if calls[i].Args["space"] == spacePlaceholder {
				// space.new ran just before: find the space by name again
				all, err := herdrSpaces(bin)
				if err != nil {
					return err
				}
				s, ok := findSpace(all, name)
				if !ok {
					return failf("err.herdr_no_space", name)
				}
				calls[i].Args["space"] = s.ID
			}
			if err := callHerdr(bin, &calls[i]); err != nil {
				return err
			}
		}
	}
	res := map[string]any{"branch": branch, "dir": bdir, "space": name, "dry_run": o.dry, "calls": calls}
	return emit(o, res, func(out io.Writer) {
		if len(calls) == 0 {
			line(out, "out.open_exists", branch, name)
		}
		for _, c := range calls {
			if o.dry {
				args, _ := json.Marshal(c.Args)
				line(out, "out.open_dry_run", c.Command, string(args))
			} else {
				line(out, "out.open_call", c.Command)
			}
		}
	})
}
