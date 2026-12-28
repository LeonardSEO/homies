package homies

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

type Container struct {
	Color   string   `json:"color"`
	Dirs    []string `json:"dirs,omitempty"`    // folders that open this container
	Shared  []string `json:"shared,omitempty"`  // extra paths, relative to the real home
	Keep    []string `json:"keep,omitempty"`    // variables that may pass into the container
	Browser string   `json:"browser,omitempty"` // "firefox", or empty for the default browser
}

type Store struct {
	Containers map[string]*Container `json:"containers"`
}

var (
	colors    = []string{"blue", "green", "orange", "red", "purple", "pink", "yellow"}
	validName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
)

// RealHome is the user's own home folder, also when homies runs inside a container.
func RealHome() (string, error) {
	if h := os.Getenv("HOMIES_REAL_HOME"); h != "" {
		return h, nil
	}
	return os.UserHomeDir()
}

func Root() string {
	if r := os.Getenv("HOMIES_ROOT"); r != "" {
		return r
	}
	home, err := RealHome()
	if err != nil {
		fmt.Fprintln(os.Stderr, "homies:", err)
		os.Exit(exitRefused)
	}
	return filepath.Join(home, ".homies")
}

func HomeDir(name string) string { return filepath.Join(Root(), name, "home") }

func configPath() string { return filepath.Join(Root(), "config.json") }

func Load() (*Store, error) {
	s := &Store{Containers: map[string]*Container{}}
	b, err := os.ReadFile(configPath())
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("%s: %w", configPath(), err)
	}
	for name, c := range s.Containers {
		if !validName.MatchString(name) || c == nil {
			return nil, fmt.Errorf("%s: invalid container %q", configPath(), name)
		}
	}
	if s.Containers == nil {
		s.Containers = map[string]*Container{}
	}
	return s, nil
}

// lockVault is for one container.
func lockVault(home string) (unlock func(), err error) {
	return lockFile(filepath.Join(filepath.Dir(home), "vault.lock"))
}

// lockStore must be held from Load to Save, or a second terminal can undo the change.
func lockStore() (unlock func(), err error) {
	if err := os.MkdirAll(Root(), 0o700); err != nil {
		return nil, err
	}
	return lockFile(filepath.Join(Root(), "config.lock"))
}

// Save replaces the file in one step, so a crash never leaves half a config.
func (s *Store) Save() error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(configPath(), string(b)+"\n")
}

func replaceIfChanged(path, content string) error {
	if have, err := os.ReadFile(path); err == nil && string(have) == content {
		return nil
	}
	return replaceFile(path, content)
}

func replaceFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(content)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Match finds the container for dir. The deepest bound folder wins.
// It compares files instead of text, which covers links, letter case and sibling names.
func (s *Store) Match(dir string) (string, *Container) {
	type root struct {
		name string
		info fs.FileInfo
	}
	var roots []root
	for name, c := range s.Containers {
		for _, d := range append(slices.Clone(c.Dirs), HomeDir(name)) {
			if info, err := os.Stat(d); err == nil {
				roots = append(roots, root{name, info})
			}
		}
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for {
		if info, err := os.Stat(dir); err == nil {
			for _, r := range roots {
				if os.SameFile(info, r.info) {
					return r.name, s.Containers[r.name]
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}
