package main

import (
	"errors"
	"path/filepath"
	"strings"
)

// containerRoot is where ddev mounts the project in the web container.
const containerRoot = "/var/www/html"

// phpArgv turns `php args...`, run in cwd inside the project at root, into
// `exec --dir <cwd in the container> php args...`. Paths under root become
// container paths, so `#!/usr/bin/env php` scripts (vendor/bin/grumphp from a
// git hook) run in the web container. Policy checks stay on the host.
func phpArgv(root, cwd string, args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, errors.New("php needs a script or options: it would read code from stdin, which the bridge does not forward")
	}
	dir, ok := toContainer(root, cwd)
	if !ok {
		return nil, errors.New("php: the current directory is outside the project")
	}
	argv := []string{"exec", "--dir", dir, "php"}
	for _, a := range args {
		if p, ok := toContainer(root, a); ok {
			a = p
		} else if name, val, found := strings.Cut(a, "="); found && strings.HasPrefix(name, "-") {
			if p, ok := toContainer(root, val); ok {
				a = name + "=" + p
			}
		}
		argv = append(argv, a)
	}
	return argv, nil
}

// toContainer maps an absolute path at or below root to the container.
func toContainer(root, path string) (string, bool) {
	if !filepath.IsAbs(path) {
		return "", false
	}
	rel, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	if rel == "." {
		return containerRoot, true
	}
	return containerRoot + "/" + filepath.ToSlash(rel), true
}
