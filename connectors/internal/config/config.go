// Package config is the connectors config file: the GraphQL connectors added with `connectors add graphql`.
// It holds no secrets (a URL and header NAMES); the values live in the Keychain. An agent can edit this
// file, so the Keychain secrets are bound to the origin that was approved (see package secret).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Connector is one GraphQL API.
type Connector struct {
	Kind      string   `json:"kind"`
	URL       string   `json:"url"`
	Headers   []string `json:"headers"`   // names only
	Mutations string   `json:"mutations"` // "ask" lists the mutate tool, "block" does not
}

// File is the whole config file.
type File struct {
	Connectors map[string]Connector `json:"connectors"`
}

// Path is $CONNECTORS_CONFIG, else ~/.config/connectors/connectors.json.
func Path() string {
	if p := os.Getenv("CONNECTORS_CONFIG"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "connectors", "connectors.json")
}

// Load reads the file; a missing file is an empty config.
func Load() (File, error) {
	f := File{Connectors: map[string]Connector{}}
	data, err := os.ReadFile(Path())
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return File{}, fmt.Errorf("%s: %w", Path(), err)
	}
	if f.Connectors == nil {
		f.Connectors = map[string]Connector{}
	}
	return f, nil
}

// Save writes the file (folder 0700, file 0600) through a temporary file, so a crash never leaves half a file.
func Save(f File) error {
	p := Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

var urlRe = regexp.MustCompile(`^(https://|http://(localhost|127\.0\.0\.1)([:/]|$))`)

// ValidURL accepts https, and http only for localhost.
func ValidURL(raw string) bool { return urlRe.MatchString(raw) }

// Origin is scheme://host[:port] of a URL, lower case: what a secret is approved for.
func Origin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("not a URL: %q", raw)
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host), nil
}
