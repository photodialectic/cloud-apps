// Package ui builds interactive huh forms for app and config editing. Forms
// gracefully degrade: when stdin is not a TTY (e.g. inside a non-interactive
// container) the caller falls back to flag-based or $EDITOR flows.
package ui

import (
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/huh"
)

// IsInteractive reports whether stdin/stdout are TTYs, i.e. whether a huh
// form can reasonably run.
func IsInteractive() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	if (fi.Mode() & os.ModeCharDevice) == 0 {
		return false
	}
	fo, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fo.Mode() & os.ModeCharDevice) != 0
}

// RunForm wraps huh.NewForm(...).Run() with consistent theme and error
// handling. It returns an error if the form is cancelled or non-interactive.
func RunForm(groups ...*huh.Group) error {
	if !IsInteractive() {
		return ErrNonInteractive
	}
	form := huh.NewForm(groups...).WithTheme(huh.ThemeBase())
	return form.Run()
}

// ErrNonInteractive is returned when a form cannot run because stdin/stdout
// are not a TTY. Callers should fall back to flags or $EDITOR.
var ErrNonInteractive = fmt.Errorf("not an interactive terminal (use flags or --raw)")

// Confirm displays a yes/no prompt. On non-interactive stdin it returns
// def (no prompt is possible).
func Confirm(prompt string, def bool, w io.Writer) bool {
	if !IsInteractive() {
		fmt.Fprintf(w, "%s (non-interactive, assuming %v)\n", prompt, def)
		return def
	}
	var v bool
	form := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title(prompt).Value(&v).Affirmative("Yes").Negative("No")))
	if err := form.Run(); err != nil {
		return def
	}
	return v
}
