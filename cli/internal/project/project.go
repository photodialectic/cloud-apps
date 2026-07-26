// Package project locates the cloud-apps project root by walking up from the
// current directory (or a given starting path) looking for docker-compose.yml.
package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var ErrNotFound = errors.New("docker-compose.yml not found (not in a cloud-apps project?)")

// Marker is the filename that identifies a project root.
const Marker = "docker-compose.yml"

// Root walks upward from dir (defaults to the process working directory) until
// it finds a directory containing Marker. It returns the absolute path of that
// directory, or ErrNotFound if it reaches the filesystem root without a match.
func Root(dir string) (string, error) {
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, Marker)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNotFound
		}
		dir = parent
	}
}

// ComposePath returns the absolute path to the project's docker-compose.yml.
func ComposePath(dir string) (string, error) {
	root, err := Root(dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "docker-compose.yml"), nil
}

// EnvPath returns the absolute path to the project's .env file.
func EnvPath(dir string) (string, error) {
	root, err := Root(dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".env"), nil
}

// MustRoot is a convenience that prints ErrNotFound to stderr and exits when
// the project root cannot be located. Intended for command entry points.
func MustRoot(dir string) string {
	root, err := Root(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	return root
}
