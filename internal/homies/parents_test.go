package homies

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

// The same tools stop at any folder between the project and the home.
func TestParentLoginsBetween(t *testing.T) {
	real := sandbox(t)
	mkdir(t, join(real, "work/client/app/src"))
	write(t, join(real, "work/.npmrc"), "//registry.npmjs.org/:_authToken=x\n")
	write(t, join(real, "work/client/.npmrc"), "//registry.npmjs.org/:_authToken=${NPM_TOKEN}\n")
	write(t, join(real, "work/.sentryclirc"), "[auth]\ntoken=x\n")
	write(t, join(real, "work/client/app/.git/config"), "[remote \"origin\"]\n\turl = https://me:x@git.test/app\n")
	write(t, join(real, "work/client/.git/config"), "[remote \"origin\"]\n\turl = https://aaaaaaaaaaaaaaaaaaaaaaaa@git.test/app\n")
	write(t, join(real, "work/.git/config"), "[remote \"origin\"]\n\turl = https://name@git.test/app\n")
	write(t, join(real, "other/.npmrc"), "//registry.npmjs.org/:_authToken=x\n")
	write(t, join(HomeDir("a"), ".npmrc"), "//registry.npmjs.org/:_authToken=own\n")
	if got := parentLogins(real, HomeDir("a")); got != nil {
		t.Errorf("the container's own login reported: %v", got)
	}
	want := []string{"~/work/client/app/.git/config", "~/work/client/.git/config", "~/work/.npmrc", "~/work/.sentryclirc"}
	if got := parentLogins(real, join(real, "work/client/app/src")); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
