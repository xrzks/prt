// Package config resolves portowner's XDG configuration and state directories.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const appName = "portowner"

// Dir returns $XDG_CONFIG_HOME/portowner, or ~/.config/portowner when
// XDG_CONFIG_HOME is unset or not absolute.
func Dir() (string, error) {
	return xdgDir("XDG_CONFIG_HOME", ".config")
}

// StateDir returns $XDG_STATE_HOME/portowner, or ~/.local/state/portowner when
// XDG_STATE_HOME is unset or not absolute.
func StateDir() (string, error) {
	return xdgDir("XDG_STATE_HOME", filepath.Join(".local", "state"))
}

// xdgDir follows the XDG base directory spec, which says relative values must
// be ignored.
func xdgDir(env, fallback string) (string, error) {
	if dir := os.Getenv(env); filepath.IsAbs(dir) {
		return filepath.Join(dir, appName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to find home directory: %w", err)
	}
	return filepath.Join(home, fallback, appName), nil
}

// ExpandPath expands $VAR references and a leading ~ in a user-supplied path.
func ExpandPath(path string) string {
	path = os.ExpandEnv(path)
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, path[1:])
}
