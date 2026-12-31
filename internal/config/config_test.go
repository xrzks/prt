package config

import (
	"path/filepath"
	"testing"
)

func TestDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	for _, tc := range []struct {
		name, env, value, want string
		dir                    func() (string, error)
	}{
		{"config absolute", "XDG_CONFIG_HOME", "/xdg/config", "/xdg/config/portowner", Dir},
		{"config relative is ignored", "XDG_CONFIG_HOME", "rel", filepath.Join(home, ".config", "portowner"), Dir},
		{"config unset", "XDG_CONFIG_HOME", "", filepath.Join(home, ".config", "portowner"), Dir},
		{"state absolute", "XDG_STATE_HOME", "/xdg/state", "/xdg/state/portowner", StateDir},
		{"state relative is ignored", "XDG_STATE_HOME", "rel", filepath.Join(home, ".local", "state", "portowner"), StateDir},
		{"state unset", "XDG_STATE_HOME", "", filepath.Join(home, ".local", "state", "portowner"), StateDir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.env, tc.value)
			got, err := tc.dir()
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExpandPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CONFIG_TEST_DIR", "/from/env")

	for in, want := range map[string]string{
		"~":                  home,
		"~/notes":            filepath.Join(home, "notes"),
		"~other/notes":       "~other/notes",
		"$CONFIG_TEST_DIR/x": "/from/env/x",
		"/abs/path":          "/abs/path",
		"rel/path":           "rel/path",
	} {
		if got := ExpandPath(in); got != want {
			t.Errorf("ExpandPath(%q) = %q, want %q", in, got, want)
		}
	}
}
