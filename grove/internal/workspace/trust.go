package workspace

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"

	"grove/internal/msg"
)

// TrustFolder marks dir as trusted in Claude Code's ~/.claude.json
// (projects[dir].hasTrustDialogAccepted), so sessions in dir and every folder below it start
// without the trust dialog. It writes nothing if dir is already trusted, if the file is missing,
// or if it does not parse; every other key is kept. Returns whether dir is trusted now.
func TrustFolder(dir string) (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	path := filepath.Join(home, ".claude.json")
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		path = filepath.Join(d, ".claude.json")
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real // Claude Code keys projects by the real path
	}
	// Claude Code sessions rewrite the file often: if it changes while we work, start again.
	// shortcut: a write landing between the last check and the rename is lost; lock if that ever shows up.
	for range 3 {
		before, err := os.Stat(path)
		if err != nil {
			return false, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return false, err
		}
		var top, projects, entry map[string]json.RawMessage
		if err := json.Unmarshal(data, &top); err != nil {
			return false, msg.Err("err.claude_json", path, err)
		}
		if top == nil {
			return false, msg.Err("err.claude_json", path, "null")
		}
		if raw, ok := top["projects"]; ok {
			if err := json.Unmarshal(raw, &projects); err != nil {
				return false, msg.Err("err.claude_json", path, err)
			}
		}
		if projects == nil {
			projects = map[string]json.RawMessage{}
		}
		if raw, ok := projects[dir]; ok {
			if err := json.Unmarshal(raw, &entry); err != nil {
				return false, msg.Err("err.claude_json", path, err)
			}
		}
		if entry == nil {
			entry = map[string]json.RawMessage{}
		}
		if string(entry["hasTrustDialogAccepted"]) == "true" {
			return true, nil
		}
		entry["hasTrustDialogAccepted"] = json.RawMessage("true")
		if projects[dir], err = marshal(entry); err != nil {
			return false, err
		}
		if top["projects"], err = marshal(projects); err != nil {
			return false, err
		}
		out, err := marshal(top)
		if err != nil {
			return false, err
		}
		tmp, err := os.CreateTemp(filepath.Dir(path), ".claude.json.grove-*")
		if err != nil {
			return false, err
		}
		_, werr := tmp.Write(append(out, '\n'))
		cerr := tmp.Close()
		if err := firstErr(werr, cerr, os.Chmod(tmp.Name(), before.Mode().Perm())); err != nil {
			os.Remove(tmp.Name())
			return false, err
		}
		if now, err := os.Stat(path); err != nil || !now.ModTime().Equal(before.ModTime()) || now.Size() != before.Size() {
			os.Remove(tmp.Name())
			continue
		}
		if err := os.Rename(tmp.Name(), path); err != nil {
			os.Remove(tmp.Name())
			return false, err
		}
		return true, nil
	}
	return false, msg.Err("err.claude_json_busy", path)
}

// marshal encodes with two-space indent and without HTML escaping, as Claude Code writes the file.
func marshal(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}
