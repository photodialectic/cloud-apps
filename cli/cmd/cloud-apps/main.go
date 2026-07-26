// Command "cloud-apps" manages the linuxserver.io app stack behind Traefik.
//
// It edits docker-compose.yml and .env in place. Run with no args for help.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "cloud-apps",
	Short: "Manage the cloud-apps Traefik + linuxserver.io stack",
	Long: `cloud-apps manages the docker-compose.yml and .env for a stack of
linuxserver.io apps behind a Traefik reverse proxy.

It edits files in place; run `+"`docker compose up -d`"+` afterwards to apply.
Commands operate on the project found by walking up from the current directory
looking for docker-compose.yml (override with --project).`,
	SilenceUsage: true,
}

// projectDir is resolved by --project; empty means auto-detect.
var projectDir string

func main() {
	rootCmd.PersistentFlags().StringVar(&projectDir, "project", "", "path to the cloud-apps project (default: auto-detect)")

	rootCmd.AddCommand(
		newAppsCmd(),
		newConfigCmd(),
		newAuthCmd(),
	)
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// resolveProject returns the project root, honoring --project then auto-detect.
func resolveProject() string {
	if projectDir != "" {
		return projectDir
	}
	return mustAutoRoot()
}

func mustAutoRoot() string {
	root, err := autoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	return root
}

// die prints err to stderr and exits 1.
func die(err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
