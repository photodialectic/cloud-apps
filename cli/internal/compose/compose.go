// Package compose reads, mutates, and writes the project's docker-compose.yml.
//
// Design: the whole file is parsed into an ordered yaml.MapSlice and re-rendered
// on every write. The traefik service and networks block are preserved by value
// (their content survives; only cosmetic formatting normalizes). App services
// are rendered from an embedded template into a fixed canonical form, which
// fixes the cross-app middleware coupling (each auth'd app gets its own
// <app>-auth middleware).
//
// Because the CLI owns formatting, the first mutation produces a one-time
// normalization diff (unquoted labels, goccy sequence indentation, traefik-first
// ordering). Subsequent mutations only touch the changed app's lines.
package compose

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/goccy/go-yaml"
)

// TraefikServiceName is the reserved service name that is not treated as an app.
const TraefikServiceName = "traefik"

// AuthMode controls whether an app has Traefik basic-auth enabled.
type AuthMode int

const (
	AuthNone    AuthMode = iota // no auth middleware
	AuthEnabled                 // basic-auth using CLOUD_APP_USER / CLOUD_APP_PASSWORD_HASH
)

func (m AuthMode) String() string {
	switch m {
	case AuthEnabled:
		return "enabled"
	default:
		return "none"
	}
}

// ParseAuthMode parses a string into an AuthMode. Returns false if unrecognized.
// "dedicated" and "shared" are accepted as aliases for "enabled" for backward
// compatibility with older compose files.
func ParseAuthMode(s string) (AuthMode, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "enabled", "on", "yes", "true":
		return AuthEnabled, true
	case "dedicated", "shared": // legacy aliases
		return AuthEnabled, true
	case "none", "off", "no", "false", "":
		return AuthNone, true
	}
	return AuthNone, false
}

// App is the typed, user-facing representation of a linuxserver.io-style app
// service. It is the in-memory model used by add/edit forms and the template
// renderer.
type App struct {
	Name                string   // service + container name; must be a valid docker name
	Image               string   // defaults to lscr.io/linuxserver/<name>:latest
	Port                int      // traefik loadbalancer port; default 3001
	Scheme              string   // http or https; default https
	InsecureSkipVerify  bool     // attach insecureSkipVerify@file serversTransport
	PUID                int      // default 1000
	PGID                int      // default 1000
	TZ                  string   // default UTC
	ShmSize             string   // default 1gb
	ConfigVolume        string   // host:container, default ./<name>-config:/config
	DataVolume          string   // host:container, default ./shared:/data
	Auth                AuthMode
	ExtraEnv            []string // additional environment entries (KEY=value)
	ExtraVolumes        []string // additional volume mounts
	ExtraLabels         []string // additional traefik labels

	// Internal: detected during parse for Normalize. coupled is true when the
	// app's auth references old per-app or shared env vars instead of
	// CLOUD_APP_USER/CLOUD_APP_PASSWORD_HASH, or when it borrowed another app's
	// middleware (e.g. OrcaSlicer referencing FreeCAD's "site-auth").
	// coupledMiddleware records the offending middleware name for the warning.
	// Normalize re-renders such apps with their own <app>-auth middleware
	// pointing at CLOUD_APP_USER/CLOUD_APP_PASSWORD_HASH.
	coupled          bool
	coupledMiddleware string
}

// Defaults applied to an App with zero-valued fields. Centralizes the
// linuxserver.io pattern so add/edit only need deviations.
func applyDefaults(a *App) {
	if a.Image == "" {
		a.Image = "lscr.io/linuxserver/" + a.Name + ":latest"
	}
	if a.Port == 0 {
		a.Port = 3001
	}
	if a.Scheme == "" {
		a.Scheme = "https"
	}
	if a.PUID == 0 {
		a.PUID = 1000
	}
	if a.PGID == 0 {
		a.PGID = 1000
	}
	if a.TZ == "" {
		a.TZ = "UTC"
	}
	if a.ShmSize == "" {
		a.ShmSize = "1gb"
	}
	if a.ConfigVolume == "" {
		a.ConfigVolume = "./" + a.Name + "-config:/config"
	}
	if a.DataVolume == "" {
		a.DataVolume = "./shared:/data"
	}
}

// CloudAppUserKey and CloudAppHashKey are the .env keys for the shared
// basic-auth credentials used by all auth'd apps.
const (
	CloudAppUserKey = "CLOUD_APP_USER"
	CloudAppHashKey = "CLOUD_APP_PASSWORD_HASH"
)

// Document is a parsed docker-compose.yml. The whole file is kept as an
// ordered MapSlice so untouched keys (traefik, networks, anything else) are
// preserved by value on write.
type Document struct {
	root yaml.MapSlice
}

// Load reads and parses the compose file at path.
func Load(path string) (*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse is defined in ordered.go (AST-based ordered parsing).

// servicesMap returns the services MapSlice and its index in root, creating
// it if absent. Returns an error if services exists but is not a MapSlice.
func (d *Document) servicesMap() (yaml.MapSlice, int, error) {
	for i, item := range d.root {
		if key(item.Key) == "services" {
			sm, ok := item.Value.(yaml.MapSlice)
			if !ok {
				return nil, i, fmt.Errorf("services: expected mapping, got %T", item.Value)
			}
			return sm, i, nil
		}
	}
	// No services key: create one at the front.
	sm := yaml.MapSlice{}
	d.root = append(yaml.MapSlice{{Key: "services", Value: sm}}, d.root...)
	return d.root[0].Value.(yaml.MapSlice), 0, nil
}

// serviceMapSlice returns the named service's value as a MapSlice, or nil.
func serviceMapSlice(sm yaml.MapSlice, name string) yaml.MapSlice {
	for _, item := range sm {
		if key(item.Key) == name {
			if m, ok := item.Value.(yaml.MapSlice); ok {
				return m
			}
			return nil
		}
	}
	return nil
}

// AppNames returns the names of all services that are not traefik, in file
// order.
func (d *Document) AppNames() ([]string, error) {
	sm, _, err := d.servicesMap()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, item := range sm {
		n := key(item.Key)
		if n == TraefikServiceName {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

// HasApp reports whether name is a non-traefik service.
func (d *Document) HasApp(name string) (bool, error) {
	names, err := d.AppNames()
	if err != nil {
		return false, err
	}
	for _, n := range names {
		if n == name {
			return true, nil
		}
	}
	return false, nil
}

// App parses the named service into an App. Returns an error if the service
// is missing or is traefik.
func (d *Document) App(name string) (*App, error) {
	if name == TraefikServiceName {
		return nil, fmt.Errorf("%q is the traefik service, not an app", name)
	}
	sm, _, err := d.servicesMap()
	if err != nil {
		return nil, err
	}
	svc := serviceMapSlice(sm, name)
	if svc == nil {
		return nil, fmt.Errorf("app %q not found", name)
	}
	return mapSliceToApp(name, svc)
}

// Apps returns all apps in file order.
func (d *Document) Apps() ([]*App, error) {
	names, err := d.AppNames()
	if err != nil {
		return nil, err
	}
	out := make([]*App, 0, len(names))
	for _, n := range names {
		a, err := d.App(n)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// SetApp renders a into a canonical service MapSlice and inserts or replaces
// the named service. The service is appended if new. Traefik is never touched.
func (d *Document) SetApp(a *App) error {
	if a.Name == TraefikServiceName {
		return fmt.Errorf("cannot manage the traefik service as an app")
	}
	if err := validateName(a.Name); err != nil {
		return err
	}
	aa := *a
	applyDefaults(&aa)
	rendered := appToMapSlice(&aa)

	sm, _, err := d.servicesMap()
	if err != nil {
		return err
	}
	for i, item := range sm {
		if key(item.Key) == a.Name {
			sm[i].Value = rendered
			return nil
		}
	}
	sm = append(sm, yaml.MapItem{Key: a.Name, Value: rendered})
	d.setServicesMap(sm)
	return nil
}

// RemoveApp deletes the named service. Returns ErrAppNotFound if absent.
func (d *Document) RemoveApp(name string) error {
	sm, _, err := d.servicesMap()
	if err != nil {
		return err
	}
	for i, item := range sm {
		if key(item.Key) == name {
			sm = append(sm[:i], sm[i+1:]...)
			d.setServicesMap(sm)
			return nil
		}
	}
	return ErrAppNotFound
}

// ErrAppNotFound is returned by RemoveApp when the named service is absent.
var ErrAppNotFound = fmt.Errorf("app not found")

// setServicesMap writes the services MapSlice back into root.
func (d *Document) setServicesMap(sm yaml.MapSlice) {
	for i, item := range d.root {
		if key(item.Key) == "services" {
			d.root[i].Value = sm
			return
		}
	}
	d.root = append(d.root, yaml.MapItem{Key: "services", Value: sm})
}

// Warning describes a normalization issue found in the existing compose file.
type Warning struct {
	App     string
	Message string
}

// String formats a warning for display.
func (w Warning) String() string {
	if w.App == "" {
		return w.Message
	}
	return w.App + ": " + w.Message
}

// Normalize re-renders every app service through the canonical template. It
// returns warnings about pre-existing auth that used old per-app env vars
// (<APP>_USER) or shared SHARED_AUTH_* vars, or apps that borrowed another
// app's middleware. All auth'd apps are re-rendered with their own <app>-auth
// middleware referencing CLOUD_APP_USER / CLOUD_APP_PASSWORD_HASH.
//
// traefik and non-app services are left untouched.
func (d *Document) Normalize() ([]Warning, error) {
	names, err := d.AppNames()
	if err != nil {
		return nil, err
	}
	var warnings []Warning
	for _, n := range names {
		a, err := d.App(n)
		if err != nil {
			return nil, err
		}
		if a.coupled {
			warnings = append(warnings, Warning{
				App:     n,
				Message: fmt.Sprintf("auth was using %q (old per-app or shared creds); switched to %q middleware with CLOUD_APP_USER/CLOUD_APP_PASSWORD_HASH — set those in .env if you haven't", a.coupledMiddleware, n+"-auth"),
			})
			a.Auth = AuthEnabled
			a.coupled = false
			a.coupledMiddleware = ""
		}
		if err := d.SetApp(a); err != nil {
			return nil, err
		}
	}
	return warnings, nil
}

// Marshal renders the document back to YAML bytes.
func (d *Document) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf, yaml.Indent(2))
	if err := enc.Encode(d.root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	// goccy omits a trailing newline; add one for git-friendliness.
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return out, nil
}

// Save writes the document to path (atomic via temp + rename).
func (d *Document) Save(path string) error {
	data, err := d.Marshal()
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// key stringifies a MapSlice key (which may be string or yaml-related type).
func key(k interface{}) string {
	if s, ok := k.(string); ok {
		return s
	}
	return fmt.Sprint(k)
}

// ValidateName checks that name is a valid docker compose service name and not
// a reserved word. Exported for use by interactive forms.
func ValidateName(name string) error { return validateName(name) }

// ValidateNameExported is an alias kept for clarity in form code.
func ValidateNameExported(name string) error { return validateName(name) }

// validateName checks that name is a valid docker compose service name and not
// a reserved word.
func validateName(name string) error {
	if name == "" {
		return fmt.Errorf("app name must not be empty")
	}
	if name == TraefikServiceName {
		return fmt.Errorf("%q is reserved", name)
	}
	if !validNameRe.MatchString(name) {
		return fmt.Errorf("app name %q must match [a-z0-9]([a-z0-9-]*[a-z0-9])?", name)
	}
	return nil
}

var validNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]*[a-z0-9]$|^[a-z][a-z0-9]*$`)
