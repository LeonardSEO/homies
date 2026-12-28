package homies

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	real := sandbox(t)
	p := func(s string) string { return filepath.Join(real, filepath.FromSlash(s)) }
	mkdir(t, p("w/a/x/y"))
	mkdir(t, p("w/a/b/c"))
	mkdir(t, p("w/ab"))
	mkdir(t, filepath.Join(HomeDir("a"), "sub"))
	s := &Store{Containers: map[string]*Container{"a": {Dirs: []string{p("w/a"), p("gone")}}, "b": {Dirs: []string{p("w/a/b")}}}}
	want := map[string]string{p("w/a"): "a", p("w/a/x/y"): "a", p("w/ab"): "", p("w"): "", p("w/a/b/c"): "b",
		filepath.Join(HomeDir("a"), "sub"): "a", p("missing"): ""}
	if os.Symlink(p("w/a"), p("link")) == nil {
		want[p("link")+string(filepath.Separator)+"x"] = "a"
	}
	if exists(p("W/A")) {
		want[p("W/A/x")] = "a"
	}
	for dir, name := range want {
		if got, _ := s.Match(dir); got != name {
			t.Errorf("Match(%s) = %q, want %q", dir, got, name)
		}
	}
}

func TestLoadBroken(t *testing.T) {
	sandbox(t)
	if s, err := Load(); err != nil || len(s.Containers) != 0 {
		t.Fatalf("missing file: %v %v", s, err)
	}
	for _, bad := range []string{"{", `{"containers":{"../../x":{}}}`, `{"containers":{"a":null}}`} {
		write(t, filepath.Join(Root(), "config.json"), bad)
		if s, err := Load(); err == nil || s != nil || !strings.Contains(err.Error(), "config.json") {
			t.Errorf("%s: got %v, %v", bad, s, err)
		}
	}
}

func TestSaveRoundTrip(t *testing.T) {
	sandbox(t)
	s := &Store{Containers: map[string]*Container{"a": {Color: "blue", Keep: []string{"X"}}}}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got.Containers["a"].Color != "blue" || got.Containers["a"].Keep[0] != "X" {
		t.Fatalf("%+v %v", got, err)
	}
}
