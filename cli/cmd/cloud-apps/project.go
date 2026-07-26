package main

import (
	"github.com/photodialectic/cloud-apps/cli/internal/project"
)

// autoRoot delegates to project.Root for testability.
func autoRoot() (string, error) {
	return project.Root("")
}
