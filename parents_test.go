package main

import (
	"slices"
	"testing"
)

func TestParentLogins(t *testing.T) {
	real := sandbox(t)
	mkdir(t, join(real, "Developer/p"))
	write(t, join(real, ".npmrc"), "; _authToken=old\nregistry=https://x.test\n")
	write(t, join(real, ".cargo/config.toml"), "[build]\njobs = 4\n")
	if got := parentLogins(real, join(real, "Developer/p")); got != nil {
		t.Fatalf("settings without a login reported: %v", got)
	}
	write(t, join(real, ".npmrc"), "//registry.npmjs.org/:_authToken=x\n")
	write(t, join(real, ".yarnrc.yml"), "npmAuthToken: \"x\"\n")
	write(t, join(real, ".cargo/config.toml"), "[registries.acme]\ntoken = \"x\"\n")
	home := build(t, real, &Container{})
	for _, dir := range []string{join(real, "Developer/p"), join(home, "Developer/p")} {
		if got, want := parentLogins(real, dir), []string{"~/.npmrc", "~/.yarnrc.yml", "~/.cargo/config.toml"}; !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", dir, got, want)
		}
	}
	if got := parentLogins(real, t.TempDir()); got != nil {
		t.Errorf("outside the home: %v", got)
	}
}
