package ports

import (
	"os"
	"path/filepath"
	"strings"
)

// markers are the files that make a folder a project.
var markers = []string{
	".git", "go.mod", "package.json", "deno.json", "Cargo.toml", "pyproject.toml", "requirements.txt",
	"manage.py", "Gemfile", "composer.json", "mix.exs", "pom.xml", "build.gradle", "build.gradle.kts",
	"Package.swift", "compose.yaml", "compose.yml", "docker-compose.yml", "justfile", "Makefile",
}

// project is the folder pid was started from: the project around its working
// directory, or else that directory itself. A process that runs in / or
// another place that says nothing gets its closest ancestor's project.
func project(pid int, procs map[int]process, dirs map[int]string, home string) string {
	if dir := dirs[pid]; telling(dir, home) {
		if root := projectRoot(dir, home); root != "" {
			return root
		}
		return dir
	}
	seen := map[int]bool{pid: true}
	for pid = procs[pid].parent; pid > 1 && !seen[pid]; pid = procs[pid].parent {
		seen[pid] = true
		if dir := dirs[pid]; telling(dir, home) {
			if root := projectRoot(dir, home); root != "" {
				return root
			}
		}
	}
	return ""
}

func telling(dir, home string) bool {
	return dir != "" && dir != "/" && dir != home &&
		!within(dir, filepath.Join(home, "Library")) && !within(dir, "/System") && !within(dir, "/Library")
}

func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+"/")
}

// projectRoot is the closest folder with a marker from dir up, below home.
func projectRoot(dir, home string) string {
	for ; dir != "/" && dir != "." && dir != home; dir = filepath.Dir(dir) {
		for _, marker := range markers {
			if _, err := os.Lstat(filepath.Join(dir, marker)); err == nil {
				return dir
			}
		}
	}
	return ""
}
