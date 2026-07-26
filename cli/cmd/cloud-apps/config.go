package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/charmbracelet/huh"
	"github.com/photodialectic/cloud-apps/cli/internal/auth"
	"github.com/photodialectic/cloud-apps/cli/internal/envfile"
	"github.com/photodialectic/cloud-apps/cli/internal/ui"
	"github.com/spf13/cobra"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage the .env file",
	}
	cmd.AddCommand(newConfigGetCmd(), newConfigSetCmd(), newConfigEditCmd(), newConfigListCmd())
	return cmd
}

func newConfigListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Aliases: []string{"ls"},
		Short: "List .env keys (values hidden for *_HASH keys)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, _, err := loadEnv()
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			for _, k := range f.Keys() {
				v := f.Get(k)
				if shouldMask(k) {
					v = "<set>"
				}
				fmt.Fprintf(w, "%s=%s\n", k, v)
			}
			return nil
		},
	}
}

func newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Print the value of a .env key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, _, err := loadEnv()
			if err != nil {
				return err
			}
			if !f.Has(args[0]) {
				return fmt.Errorf("key %q not found in .env", args[0])
			}
			fmt.Fprintln(cmd.OutOrStdout(), f.Get(args[0]))
			return nil
		},
	}
}

func newConfigSetCmd() *cobra.Command {
	var rawHash bool
	var cost int
	cmd := &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a .env key (*_HASH keys are bcrypt-hashed from plaintext unless --raw-hash)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, path, err := loadEnv()
			if err != nil {
				return err
			}
			value := args[1]
			if shouldHash(args[0]) && !rawHash {
				h, err := auth.HashOrErr(value, cost)
				if err != nil {
					return err
				}
				value = h
			} else if shouldEscape(args[0]) {
				value = envfile.Escape(value)
			}
			f.Set(args[0], value)
			if err := saveEnv(f, path); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "set %s\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&rawHash, "raw-hash", false, "value is already a hash; skip bcrypt (still $-escapes)")
	cmd.Flags().IntVar(&cost, "cost", 0, "bcrypt cost (default 10)")
	return cmd
}

func newConfigEditCmd() *cobra.Command {
	var raw bool
	cmd := &cobra.Command{
		Use:   "edit",
		Short: "Edit .env values interactively (*_HASH fields accept new plaintext passwords)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, path, err := loadEnv()
			if err != nil {
				return err
			}
			if raw {
				editor := os.Getenv("EDITOR")
				if editor == "" {
					return fmt.Errorf("$EDITOR is not set (raw edit is native-only)")
				}
				return runEditor(editor, path)
			}
			if !ui.IsInteractive() {
				return fmt.Errorf("config edit requires an interactive terminal (use --raw for $EDITOR)")
			}
			if err := envForm(f); err != nil {
				return err
			}
			return saveEnv(f, path)
		},
	}
	cmd.Flags().BoolVar(&raw, "raw", false, "open .env in $EDITOR instead of the form (native only)")
	return cmd
}

// envForm builds a huh form from the editable .env keys. *_HASH keys are
// shown as blank password fields; a non-blank entry is bcrypt-hashed on
// save, while a blank entry preserves the existing value.
func envForm(f *envfile.File) error {
	keys := editableKeys(f)
	if len(keys) == 0 {
		return fmt.Errorf(".env is empty; copy .env.example first")
	}
	type holder struct {
		k, v   string
		isHash bool
	}
	holders := make([]holder, len(keys))
	var fields []huh.Field
	for i, k := range keys {
		isHash := shouldHash(k)
		holders[i] = holder{k: k, isHash: isHash}
		if !isHash {
			holders[i].v = f.Get(k)
		}
		in := huh.NewInput().Value(&holders[i].v)
		if isHash {
			in.Title(k + " (new password, hashed on save; blank keeps current)")
			in.EchoMode(huh.EchoModePassword)
			if f.Get(k) != "" {
				in.Placeholder("***")
			}
		} else {
			in.Title(k)
			if shouldMask(k) {
				in.EchoMode(huh.EchoModePassword)
			}
		}
		fields = append(fields, in)
	}
	if err := ui.RunForm(huh.NewGroup(fields...)); err != nil {
		return err
	}
	for _, h := range holders {
		if h.isHash {
			if h.v == "" {
				continue
			}
			hashed, err := auth.HashOrErr(h.v, 0)
			if err != nil {
				return err
			}
			f.Set(h.k, hashed)
		} else {
			f.Set(h.k, h.v)
		}
	}
	return nil
}

// editableKeys returns all keys in file order.
func editableKeys(f *envfile.File) []string {
	return f.Keys()
}

// shouldMask hides hash values in `config list`.
func shouldMask(k string) bool {
	return contains(k, "HASH") || contains(k, "PASSWORD")
}

// shouldHash reports whether the key should store a bcrypt hash, meaning
// `config set` / `config edit` accept plaintext and hash it.
func shouldHash(k string) bool {
	return contains(k, "HASH")
}

// shouldEscape $-doubles values for *_HASH / *_PASSWORD keys.
func shouldEscape(k string) bool {
	return contains(k, "HASH") || contains(k, "PASSWORD")
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// runEditor invokes editor on path.
func runEditor(editor, path string) error {
	c := exec.Command(editor, path)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}
