package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/charmbracelet/huh"
	"github.com/photodialectic/cloud-apps/cli/internal/auth"
	"github.com/photodialectic/cloud-apps/cli/internal/compose"
	"github.com/photodialectic/cloud-apps/cli/internal/envfile"
	"github.com/photodialectic/cloud-apps/cli/internal/ui"
	"github.com/spf13/cobra"
)

func newAppsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "apps",
		Short: "Manage linuxserver.io app services",
	}
	cmd.AddCommand(
		newAppsListCmd(),
		newAppsAddCmd(),
		newAppsRemoveCmd(),
		newAppsEditCmd(),
		newAppsNormalizeCmd(),
	)
	return cmd
}

func newAppsListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List configured apps",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			doc, err := loadCompose()
			if err != nil {
				return err
			}
			apps, err := doc.Apps()
			if err != nil {
				return err
			}
			if len(apps) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "(no apps configured)")
				return nil
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%-14s %-40s %-6s %-10s %s\n", "APP", "IMAGE", "PORT", "AUTH", "URL")
			for _, a := range apps {
				url := appURL(a.Name)
				fmt.Fprintf(w, "%-14s %-40s %-6d %-10s %s\n", a.Name, a.Image, a.Port, a.Auth, url)
			}
			return nil
		},
	}
}

func newAppsAddCmd() *cobra.Command {
	var (
		image   string
		port    int
		authStr string
		scheme  string
	)
	cmd := &cobra.Command{
		Use:   "add [name]",
		Short: "Add a new linuxserver.io app service",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			doc, err := loadCompose()
			if err != nil {
				return err
			}
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
		a := &compose.App{
			Name:   name,
			Image:  image,
			Port:   port,
			Scheme: scheme,
			Auth:   compose.AuthEnabled,
		}
		if authStr != "" {
			m, ok := compose.ParseAuthMode(authStr)
			if !ok {
				return fmt.Errorf("invalid --auth %q (enabled|none)", authStr)
			}
			a.Auth = m
		}

		if name == "" || (image == "" && port == 0 && authStr == "" && scheme == "") {
			if ui.IsInteractive() {
				pw, err := appForm(a, true)
				if err != nil {
					return err
				}
				if err := setAuthPassword(a, pw); err != nil {
					return err
				}
			} else if name == "" {
				return fmt.Errorf("app name is required (pass as argument or run interactively)")
			}
		}

			if exists, _ := doc.HasApp(a.Name); exists {
				return fmt.Errorf("app %q already exists; use `apps edit` to modify", a.Name)
			}
			if err := doc.SetApp(a); err != nil {
				return err
			}
			if err := ensureAuthEnv(a); err != nil {
				return err
			}
			if err := saveCompose(doc); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "added app %q\n", a.Name)
			printAuthHint(cmd.OutOrStdout(), a)
			return nil
		},
	}
	cmd.Flags().StringVar(&image, "image", "", "container image (default lscr.io/linuxserver/<name>:latest)")
	cmd.Flags().IntVar(&port, "port", 0, "traefik loadbalancer port (default 3001)")
	cmd.Flags().StringVar(&authStr, "auth", "", "auth mode: enabled|none (default enabled)")
	cmd.Flags().StringVar(&scheme, "scheme", "", "http or https (default https)")
	return cmd
}

func newAppsRemoveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "remove [name]",
		Aliases: []string{"rm"},
		Short:   "Remove an app service",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			doc, err := loadCompose()
			if err != nil {
				return err
			}
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			if name == "" {
				names, err := doc.AppNames()
				if err != nil {
					return err
				}
				if len(names) == 0 {
					return fmt.Errorf("no apps to remove")
				}
				if ui.IsInteractive() {
					if err := huh.NewSelect[string]().Title("App to remove").Options(toHuhOptions(names)...).Value(&name).Run(); err != nil {
						return err
					}
				} else {
					return fmt.Errorf("app name is required (pass as argument or run interactively)")
				}
			}
			if err := doc.RemoveApp(name); err != nil {
				return err
			}
			// Shared CLOUD_APP_* creds are not removed — other apps may use them.
			if err := saveCompose(doc); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed app %q\n", name)
			return nil
		},
	}
	return cmd
}

func newAppsEditCmd() *cobra.Command {
	var raw bool
	cmd := &cobra.Command{
		Use:   "edit [name]",
		Short: "Edit an app's settings interactively",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			doc, err := loadCompose()
			if err != nil {
				return err
			}
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			if name == "" {
				names, err := doc.AppNames()
				if err != nil {
					return err
				}
				if len(names) == 0 {
					return fmt.Errorf("no apps to edit")
				}
				if ui.IsInteractive() {
					if err := huh.NewSelect[string]().Title("App to edit").Options(toHuhOptions(names)...).Value(&name).Run(); err != nil {
						return err
					}
				} else {
					return fmt.Errorf("app name is required (pass as argument or run interactively)")
				}
			}
			a, err := doc.App(name)
			if err != nil {
				return err
			}
		oldAuth := a.Auth
		if raw {
			return editRawCompose()
		}
		if !ui.IsInteractive() {
			return fmt.Errorf("edit requires an interactive terminal (use --raw to open $EDITOR, or set fields via flags in a future version)")
		}
		pw, err := appForm(a, false)
		if err != nil {
			return err
		}
		if err := doc.SetApp(a); err != nil {
			return err
		}
		if a.Auth != oldAuth {
			if err := ensureAuthEnv(a); err != nil {
				return err
			}
		}
		if err := setAuthPassword(a, pw); err != nil {
			return err
		}
			if err := saveCompose(doc); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "updated app %q\n", a.Name)
			return nil
		},
	}
	cmd.Flags().BoolVar(&raw, "raw", false, "open docker-compose.yml in $EDITOR instead of the form (native only)")
	return cmd
}

func newAppsNormalizeCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "normalize",
		Short: "Re-render all apps through the canonical template (fixes cross-app auth coupling)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			doc, err := loadCompose()
			if err != nil {
				return err
			}
			warnings, err := doc.Normalize()
			if err != nil {
				return err
			}
			if dryRun {
				out, _ := doc.Marshal()
				fmt.Fprintf(cmd.OutOrStdout(), "--- normalized (dry run) ---\n%s", out)
			} else {
				if err := saveCompose(doc); err != nil {
					return err
				}
				if hasAnyAuthEnabled(doc) {
					if err := ensureAuthEnv(&compose.App{Auth: compose.AuthEnabled}); err != nil {
						return err
					}
				}
			}
			if len(warnings) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "nothing to normalize; all apps are canonical.")
				return nil
			}
			fmt.Fprintln(cmd.OutOrStdout(), "warnings:")
			for _, w := range warnings {
				fmt.Fprintf(cmd.OutOrStdout(), "  - %s\n", w)
			}
			if !dryRun {
				fmt.Fprintf(cmd.OutOrStdout(), "\nreview .env and set %s/%s (generate a hash with: cloud-apps auth hash <password>).\n", compose.CloudAppUserKey, compose.CloudAppHashKey)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the normalized compose without writing")
	return cmd
}

// hasAnyAuthEnabled reports whether any app in doc has auth enabled.
func hasAnyAuthEnabled(doc *compose.Document) bool {
	apps, err := doc.Apps()
	if err != nil {
		return false
	}
	for _, a := range apps {
		if a.Auth == compose.AuthEnabled {
			return true
		}
	}
	return false
}

// --- helpers ---

func loadCompose() (*compose.Document, error) {
	root := resolveProject()
	return compose.Load(filepath.Join(root, "docker-compose.yml"))
}

func saveCompose(doc *compose.Document) error {
	root := resolveProject()
	path := filepath.Join(root, "docker-compose.yml")
	if err := backup(path); err != nil {
		return err
	}
	return doc.Save(path)
}

func loadEnv() (*envfile.File, string, error) {
	root := resolveProject()
	path := filepath.Join(root, ".env")
	f, err := envfile.Read(path)
	return f, path, err
}

func saveEnv(f *envfile.File, path string) error {
	if err := backup(path); err != nil {
		return err
	}
	return f.Write(path)
}

// backup copies path to path.bak if it exists.
func backup(path string) error {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path+".bak", data, 0o600)
}

// appURL returns the predicted URL for an app using BASE_DOMAIN from .env.
func appURL(name string) string {
	root := resolveProject()
	envPath := filepath.Join(root, ".env")
	f, err := envfile.Read(envPath)
	if err != nil {
		return "https://" + name + ".<BASE_DOMAIN>"
	}
	domain := f.Get("BASE_DOMAIN")
	if domain == "" {
		domain = "<BASE_DOMAIN>"
	}
	return "https://" + name + "." + domain
}

// ensureAuthEnv ensures the shared .env auth keys exist if auth is enabled.
func ensureAuthEnv(a *compose.App) error {
	if a.Auth != compose.AuthEnabled {
		return nil
	}
	f, path, err := loadEnv()
	if err != nil {
		return err
	}
	f.EnsureBlock("cloud-app auth", []string{compose.CloudAppUserKey, compose.CloudAppHashKey})
	return saveEnv(f, path)
}

// setAuthPassword hashes plaintext and writes it to CLOUD_APP_PASSWORD_HASH.
// Empty password is a no-op (keep current value).
func setAuthPassword(a *compose.App, plaintext string) error {
	if plaintext == "" || a.Auth != compose.AuthEnabled {
		return nil
	}
	h, err := auth.HashOrErr(plaintext, 0)
	if err != nil {
		return err
	}
	f, path, err := loadEnv()
	if err != nil {
		return err
	}
	f.Set(compose.CloudAppHashKey, h)
	return saveEnv(f, path)
}

func printAuthHint(w io.Writer, a *compose.App) {
	if a.Auth == compose.AuthEnabled {
		fmt.Fprintf(w, "set credentials in .env: %s, %s\n", compose.CloudAppUserKey, compose.CloudAppHashKey)
		fmt.Fprintln(w, "  generate a hash with: cloud-apps auth hash <password>")
	}
}

// editRawCompose opens docker-compose.yml in $EDITOR (native only).
func editRawCompose() error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		return fmt.Errorf("$EDITOR is not set (raw edit is native-only and unavailable in a container)")
	}
	root := resolveProject()
	path := filepath.Join(root, "docker-compose.yml")
	return runEditor(editor, path)
}

// toHuhOptions converts a string slice to huh option slice.
func toHuhOptions(items []string) []huh.Option[string] {
	out := make([]huh.Option[string], 0, len(items))
	for _, it := range items {
		out = append(out, huh.NewOption(it, it))
	}
	return out
}

// _ keeps strconv referenced for future port parsing in forms.
var _ = strconv.Itoa
