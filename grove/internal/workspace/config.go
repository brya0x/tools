package workspace

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"grove/internal/msg"
)

// ConfigFile is the only workspace config: a workspace is the folder that holds it.
const ConfigFile = "grove.toml"

//go:embed templates/grove.toml
var configTemplate string

// Defaults for the options a grove.toml may leave out.
const (
	defaultBase  = 20000
	defaultStep  = 100
	defaultSpace = "{name}"
	defaultMain  = "principal"
)

// Repo is one [[repos]] entry. The order of the list is the PR merge order.
type Repo struct {
	Name  string   `toml:"name" json:"name"`
	URL   string   `toml:"url" json:"url"`
	Setup []string `toml:"setup,omitempty" json:"setup"` // shell commands, run in each fresh clone
}

// Secret maps one file of .secrets/ (flat: one level, one file per secret) to a path in a repo's clone.
// The link is made at `to`; grove never reads or copies the file.
type Secret struct {
	File string `toml:"file" json:"file"` // a file directly in .secrets/
	Repo string `toml:"repo" json:"repo"`
	To   string `toml:"to" json:"to"` // relative to the clone, no ".."
}

// Config is the whole of grove.toml.
type Config struct {
	Name    string         `toml:"name" json:"name"`
	Repos   []Repo         `toml:"repos" json:"repos"`
	Secrets []Secret       `toml:"secrets,omitempty" json:"secrets"`
	Ports   Ports          `toml:"ports" json:"ports"`
	Apps    map[string]App `toml:"apps,omitempty" json:"apps"`
	Herdr   Herdr          `toml:"herdr" json:"herdr"`
}

// Ports: a branch's port for an offset is base + step*slot + offset.
type Ports struct {
	Base    int            `toml:"base" json:"base"`
	Step    int            `toml:"step" json:"step"`
	Offsets map[string]int `toml:"offsets,omitempty" json:"offsets"`
}

// App is what `grove run <app>` runs, in <branch>/<repo>/<dir>.
type App struct {
	Repo string `toml:"repo" json:"repo"`
	Dir  string `toml:"dir,omitempty" json:"dir"`
	Cmd  string `toml:"cmd" json:"cmd"`
}

// Herdr: one space for the workspace. `grove open <branch>` adds a tab per branch to it.
type Herdr struct {
	Space string   `toml:"space" json:"space"`         // name template; {name} is the workspace name
	Main  string   `toml:"main" json:"main"`           // the space's first tab, in the workspace folder
	Argv  []string `toml:"argv,omitempty" json:"argv"` // what each branch tab runs (default: a shell)
}

var (
	repoNameRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	offsetNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`) // becomes GROVE_PORT_<NAME> in upper case
)

// Names that clash with the workspace layout.
var reservedRepoNames = map[string]bool{"branches": true, ".secrets": true}

// ParseConfig reads grove.toml and checks it. Unknown keys are errors (a typo must not pass silently).
func ParseConfig(src string) (Config, error) {
	var c Config
	md, err := toml.Decode(src, &c)
	if err != nil {
		var pe toml.ParseError
		if errors.As(err, &pe) {
			return c, msg.Err("err.cfg_parse", pe.Position.Line, pe.Message)
		}
		return c, msg.Err("err.cfg_type", err)
	}
	if u := md.Undecoded(); len(u) > 0 {
		return c, msg.Err("err.cfg_unknown_key", u[0].String())
	}
	if c.Ports.Base == 0 {
		c.Ports.Base = defaultBase
	}
	if c.Ports.Step == 0 {
		c.Ports.Step = defaultStep
	}
	if c.Herdr.Space == "" {
		c.Herdr.Space = defaultSpace
	}
	if c.Herdr.Main == "" {
		c.Herdr.Main = defaultMain
	}
	// empty lists and maps, not null, so that --json always has the same shape
	if c.Repos == nil {
		c.Repos = []Repo{}
	}
	for i := range c.Repos {
		if c.Repos[i].Setup == nil {
			c.Repos[i].Setup = []string{}
		}
	}
	if c.Secrets == nil {
		c.Secrets = []Secret{}
	}
	if c.Ports.Offsets == nil {
		c.Ports.Offsets = map[string]int{}
	}
	if c.Apps == nil {
		c.Apps = map[string]App{}
	}
	return c, c.validate()
}

// validate checks what the loader can: names, ports, and references between apps, repos and tabs.
// Errors name the key path (repos[2].url), since decoding has no line numbers left.
func (c Config) validate() error {
	names := map[string]bool{}
	for i, r := range c.Repos {
		k := fmt.Sprintf("repos[%d]", i+1)
		if !repoNameRe.MatchString(r.Name) || reservedRepoNames[r.Name] {
			return msg.Err("err.cfg_repo_name", k+".name", r.Name)
		}
		if names[r.Name] {
			return msg.Err("err.cfg_repo_dup", k+".name", r.Name)
		}
		names[r.Name] = true
		if r.URL == "" || strings.HasPrefix(r.URL, "-") {
			return msg.Err("err.cfg_repo_url", k+".url", r.URL)
		}
	}

	files := map[string]bool{}
	tos := map[string]bool{}
	for i, sc := range c.Secrets {
		k := fmt.Sprintf("secrets[%d]", i+1)
		if sc.File == "" || strings.Contains(sc.File, "/") || sc.File == "." || sc.File == ".." {
			return msg.Err("err.cfg_secret_file", k+".file", sc.File)
		}
		if files[sc.File] {
			return msg.Err("err.cfg_secret_dup", k+".file", sc.File)
		}
		files[sc.File] = true
		if !names[sc.Repo] {
			return msg.Err("err.cfg_secret_repo", k+".repo", sc.Repo)
		}
		if !filepath.IsLocal(sc.To) || filepath.Clean(sc.To) == "." {
			return msg.Err("err.cfg_secret_to", k+".to", sc.To)
		}
		key := sc.Repo + "\x00" + filepath.Clean(sc.To)
		if tos[key] {
			return msg.Err("err.cfg_secret_to_dup", k+".to", sc.To, sc.Repo)
		}
		tos[key] = true
	}

	p := c.Ports
	if p.Step < 1 {
		return msg.Err("err.cfg_ports_step", p.Step)
	}
	if p.Base < 1024 || p.Base > 65535 {
		return msg.Err("err.cfg_ports_base", p.Base)
	}
	maxOff := 0
	byValue := map[int]string{}
	for _, name := range sortedKeys(p.Offsets) {
		off := p.Offsets[name]
		k := "ports.offsets." + name
		if !offsetNameRe.MatchString(name) {
			return msg.Err("err.cfg_offset_name", k)
		}
		if off < 0 || off >= p.Step {
			return msg.Err("err.cfg_offset_range", k, p.Step)
		}
		if other, dup := byValue[off]; dup {
			return msg.Err("err.cfg_offset_dup", k, other)
		}
		byValue[off] = name
		maxOff = max(maxOff, off)
	}
	if p.Base+maxOff > 65535 {
		return msg.Err("err.cfg_ports_range", p.Base, maxOff)
	}

	for _, name := range sortedKeys(c.Apps) {
		a := c.Apps[name]
		k := "apps." + name
		if !repoNameRe.MatchString(name) {
			return msg.Err("err.cfg_app_name", k)
		}
		if !names[a.Repo] {
			return msg.Err("err.cfg_app_repo", k, a.Repo)
		}
		if a.Cmd == "" {
			return msg.Err("err.cfg_app_cmd", k)
		}
		if a.Dir != "" && !filepath.IsLocal(a.Dir) {
			return msg.Err("err.cfg_app_dir", k, a.Dir)
		}
	}

	return nil
}

// PortsOf returns the port of each offset for a slot. It fails when a port would pass 65535.
func (c Config) PortsOf(slot int) (map[string]int, error) {
	if c.Ports.Base+c.Ports.Step*slot > 65535 {
		return nil, msg.Err("err.no_port_slot", slot)
	}
	out := make(map[string]int, len(c.Ports.Offsets))
	for name, off := range c.Ports.Offsets {
		port := c.Ports.Base + c.Ports.Step*slot + off
		if port > 65535 {
			return nil, msg.Err("err.no_port_slot", slot)
		}
		out[name] = port
	}
	return out, nil
}

// SecretsOf returns the secrets that link into the clone of repo.
func (c Config) SecretsOf(repo string) []Secret {
	var out []Secret
	for _, s := range c.Secrets {
		if s.Repo == repo {
			out = append(out, s)
		}
	}
	return out
}

// Open walks up from dir to the folder that holds grove.toml and loads it.
func Open(dir string) (*Workspace, error) {
	root, ok := findUp(dir, ConfigFile)
	if !ok {
		if _, legacy := findUp(dir, "repos.txt"); legacy {
			return nil, msg.Err("err.legacy_repos", dir)
		}
		return nil, msg.Err("err.no_workspace", dir)
	}
	path := filepath.Join(root, ConfigFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg, err := ParseConfig(string(data))
	if err != nil {
		return nil, msg.Err("err.cfg_in", path, err)
	}
	if cfg.Name == "" {
		cfg.Name = filepath.Base(root)
	}
	return &Workspace{Root: root, Config: cfg}, nil
}

// InitConfig makes sure the workspace for dir has a grove.toml. An existing one is left alone.
// A repos.txt without one is converted (grove.toml is written, then repos.txt removed). Otherwise
// a commented grove.toml is written in the workspace folder, or in dir when there is none.
// It returns the workspace root and what happened: "exists", "converted" or "created".
func InitConfig(dir string) (root, state string, err error) {
	if root, ok := findUp(dir, ConfigFile); ok {
		return root, "exists", nil
	}
	root, legacy := findUp(dir, "repos.txt")
	if !legacy {
		root, state = dir, "created"
		return root, state, writeConfig(root, nil)
	}
	data, err := os.ReadFile(filepath.Join(root, "repos.txt"))
	if err != nil {
		return "", "", err
	}
	repos, err := ParseRepos(string(data))
	if err != nil {
		return "", "", err
	}
	if err := writeConfig(root, repos); err != nil {
		return "", "", err
	}
	if err := os.Remove(filepath.Join(root, "repos.txt")); err != nil {
		return "", "", err
	}
	return root, "converted", nil
}

// writeConfig writes a grove.toml with every option shown and the repos filled in. It must load
// back: a generated file that the loader rejects is never written.
func writeConfig(root string, repos []Repo) error {
	name := filepath.Base(root)
	var b strings.Builder
	for _, r := range repos {
		fmt.Fprintf(&b, "[[repos]]\nname = %q\nurl  = %q\n\n", r.Name, r.URL)
	}
	text := strings.NewReplacer("{{name}}", fmt.Sprintf("%q", name), "{{repos}}", b.String()).Replace(configTemplate)
	if _, err := ParseConfig(text); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(root, ConfigFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return msg.Err("err.cfg_exists", filepath.Join(root, ConfigFile))
	}
	if err != nil {
		return err
	}
	_, werr := f.WriteString(text)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

// findUp returns the nearest folder from dir upwards that contains file.
func findUp(dir, file string) (string, bool) {
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, file)); err == nil {
			return d, true
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", false
		}
		d = parent
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
