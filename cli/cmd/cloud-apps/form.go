package main

import (
	"strconv"

	"github.com/charmbracelet/huh"
	"github.com/photodialectic/cloud-apps/cli/internal/compose"
	"github.com/photodialectic/cloud-apps/cli/internal/ui"
)

// appForm runs an interactive huh form editing the fields of a. When add is
// true the name field is editable; otherwise it is read-only. The returned
// password is the plaintext entered by the user (empty = no change); the
// caller is responsible for hashing it into .env.
func appForm(a *compose.App, add bool) (password string, err error) {
	name := a.Name
	image := a.Image
	scheme := a.Scheme
	if scheme == "" {
		scheme = "https"
	}
	portStr := strconv.Itoa(a.Port)
	if a.Port == 0 {
		portStr = "3001"
	}
	authStr := a.Auth.String()
	if authStr == "none" {
		authStr = "no"
	}
	authEnabled := authStr == "yes" || authStr == "enabled"
	insecure := a.InsecureSkipVerify

	var fields []huh.Field

	if add {
		fields = append(fields, huh.NewInput().
			Title("App name").
			Description("lowercase, used for service + container + subdomain").
			Value(&name).
			Validate(func(s string) error {
				return compose.ValidateNameExported(s)
			}))
	}

	fields = append(fields,
		huh.NewInput().
			Title("Image").
			Description("leave blank for lscr.io/linuxserver/<name>:latest").
			Value(&image),
		huh.NewInput().
			Title("Port").
			Description("traefik loadbalancer port").
			Value(&portStr).
			Validate(func(s string) error {
				_, err := strconv.Atoi(s)
				if err != nil {
					return err
				}
				return nil
			}),
		huh.NewSelect[string]().
			Title("Scheme").
			Options(huh.NewOption("https", "https"), huh.NewOption("http", "http")).
			Value(&scheme),
		huh.NewConfirm().
			Title("Enable basic auth?").
			Description("uses CLOUD_APP_USER / CLOUD_APP_PASSWORD_HASH from .env").
			Value(&authEnabled),
		huh.NewInput().
			Title("Password").
			Description("plaintext; hashed and written to .env on save (blank = keep current)").
			EchoMode(huh.EchoModePassword).
			Value(&password),
		huh.NewConfirm().
			Title("Insecure skip verify?").
			Description("for self-signed app certs (linuxserver.io web UIs)").
			Value(&insecure),
	)

	group := huh.NewGroup(fields...)
	if err := ui.RunForm(group); err != nil {
		return "", err
	}

	a.Name = name
	a.Image = image
	a.Scheme = scheme
	if p, err := strconv.Atoi(portStr); err == nil {
		a.Port = p
	}
	if authEnabled {
		a.Auth = compose.AuthEnabled
	} else {
		a.Auth = compose.AuthNone
	}
	a.InsecureSkipVerify = insecure
	return password, nil
}
