package compose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestRoundTrip_LoadMarshal parses the input compose and re-marshals it. The
// content (services, labels, env, volumes) must be preserved; only cosmetic
// formatting may differ. We assert on structural content, not exact bytes.
func TestRoundTrip_LoadMarshal(t *testing.T) {
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := doc.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	// Re-parse output and compare the parsed object trees for content equality.
	var orig, rendered yaml.MapSlice
	if err := yaml.Unmarshal(mustRead(t, filepath.Join("testdata", "input-compose.yml")), &orig); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(out, &rendered); err != nil {
		t.Fatalf("rendered output is not valid YAML: %v\n%s", err, out)
	}

	if !mapSliceEqual(orig, rendered) {
		t.Errorf("round-trip content mismatch\n--- rendered ---\n%s", out)
	}
}

func mapSliceEqual(a, b yaml.MapSlice) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if key(a[i].Key) != key(b[i].Key) {
			return false
		}
		if !valueEqual(a[i].Value, b[i].Value) {
			return false
		}
	}
	return true
}

func valueEqual(a, b interface{}) bool {
	am, aOK := a.(yaml.MapSlice)
	bm, bOK := b.(yaml.MapSlice)
	if aOK || bOK {
		if !aOK || !bOK {
			return false
		}
		return mapSliceEqual(am, bm)
	}
	as, aOK := a.([]interface{})
	bs, bOK := b.([]interface{})
	if aOK || bOK {
		if !aOK || !bOK {
			return false
		}
		if len(as) != len(bs) {
			return false
		}
		for i := range as {
			if !valueEqual(as[i], bs[i]) {
				return false
			}
		}
		return true
	}
	return toString(a) == toString(b)
}

func TestAppNames(t *testing.T) {
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	names, err := doc.AppNames()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"freecad", "orcaslicer"}
	if len(names) != len(want) {
		t.Fatalf("AppNames = %v, want %v", names, want)
	}
	for i, n := range names {
		if n != want[i] {
			t.Errorf("AppNames[%d] = %q, want %q", i, n, want[i])
		}
	}
}

func TestApp_ParseDedicated(t *testing.T) {
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := doc.App("freecad")
	if err != nil {
		t.Fatal(err)
	}
	// freecad uses old per-app FREECAD_USER creds → detected as enabled but coupled
	if a.Auth != AuthEnabled {
		t.Errorf("freecad auth = %v, want enabled", a.Auth)
	}
	if !a.coupled {
		t.Error("freecad should be coupled (old per-app creds)")
	}
	if a.Image != "lscr.io/linuxserver/freecad:latest" {
		t.Errorf("image = %q", a.Image)
	}
	if a.Port != 3001 {
		t.Errorf("port = %d, want 3001", a.Port)
	}
	if a.Scheme != "https" {
		t.Errorf("scheme = %q", a.Scheme)
	}
	if !a.InsecureSkipVerify {
		t.Error("want InsecureSkipVerify true")
	}
	if a.ConfigVolume != "./config:/config" {
		t.Errorf("configVolume = %q", a.ConfigVolume)
	}
	if a.DataVolume != "./shared:/data" {
		t.Errorf("dataVolume = %q", a.DataVolume)
	}
}

func TestApp_ParseBorrowedMiddleware(t *testing.T) {
	// OrcaSlicer borrows FreeCAD's site-auth middleware (sets
	// routers.orcaslicer.middlewares=site-auth but defines no basicauth label
	// locally) → detected as coupled.
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := doc.App("orcaslicer")
	if err != nil {
		t.Fatal(err)
	}
	if !a.coupled {
		t.Errorf("expected coupled=true for orcaslicer, got auth=%v mw=%q", a.Auth, a.coupledMiddleware)
	}
	if a.coupledMiddleware != "site-auth" {
		t.Errorf("coupledMiddleware = %q, want site-auth", a.coupledMiddleware)
	}
}

func TestSetApp_AddNew(t *testing.T) {
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Name: "blender", Auth: AuthEnabled}
	if err := doc.SetApp(a); err != nil {
		t.Fatal(err)
	}
	out, err := doc.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "blender:") {
		t.Error("blender not in output")
	}
	if !strings.Contains(string(out), "traefik.http.routers.blender.rule=Host(`blender.${BASE_DOMAIN}`)") {
		t.Error("blender router label missing")
	}
	if !strings.Contains(string(out), "blender-auth") {
		t.Error("blender-auth middleware missing")
	}
	if !strings.Contains(string(out), "${CLOUD_APP_USER}:${CLOUD_APP_PASSWORD_HASH}") {
		t.Error("CLOUD_APP creds missing")
	}
	// traefik service must still be present.
	if !strings.Contains(string(out), "traefik-dashboard") {
		t.Error("traefik service clobbered")
	}
}

func TestSetApp_ReplaceExisting(t *testing.T) {
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := doc.App("freecad")
	if err != nil {
		t.Fatal(err)
	}
	a.Port = 8080
	a.Auth = AuthEnabled
	a.coupled = false
	a.coupledMiddleware = ""
	if err := doc.SetApp(a); err != nil {
		t.Fatal(err)
	}
	out, err := doc.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "server.port=8080") {
		t.Error("port change not rendered")
	}
	if !strings.Contains(string(out), "${CLOUD_APP_USER}:${CLOUD_APP_PASSWORD_HASH}") {
		t.Error("CLOUD_APP creds not rendered")
	}
	// Re-rendering freecad removes its site-auth *definition* (basicauth.users).
	// OrcaSlicer still *references* site-auth (it borrows) — only normalize
	// fixes that, so we assert only the definition is gone, not the string.
	if strings.Contains(string(out), "middlewares.site-auth.basicauth.users") {
		t.Error("freecad's site-auth basicauth definition should be gone after re-render")
	}
	if !strings.Contains(string(out), "freecad-auth") {
		t.Error("freecad-auth middleware should be present after re-render")
	}
}

func TestRemoveApp(t *testing.T) {
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.RemoveApp("orcaslicer"); err != nil {
		t.Fatal(err)
	}
	names, _ := doc.AppNames()
	for _, n := range names {
		if n == "orcaslicer" {
			t.Error("orcaslicer still present")
		}
	}
	out, _ := doc.Marshal()
	if strings.Contains(string(out), "orcaslicer") {
		t.Error("orcaslicer in rendered output")
	}
	if !strings.Contains(string(out), "freecad") {
		t.Error("freecad should remain")
	}
}

func TestRemoveApp_NotFound(t *testing.T) {
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.RemoveApp("nope"); err != ErrAppNotFound {
		t.Errorf("got %v, want ErrAppNotFound", err)
	}
}

func TestNormalize_FixesSiteAuth(t *testing.T) {
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	warnings, err := doc.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	out, _ := doc.Marshal()
	s := string(out)
	// No site-auth references should remain.
	if strings.Contains(s, "site-auth") {
		t.Errorf("site-auth still present after normalize:\n%s", s)
	}
	// No old per-app cred references should remain.
	if strings.Contains(s, "FREECAD_USER") || strings.Contains(s, "FREECAD_PASSWORD_HASH") {
		t.Errorf("old per-app creds still present after normalize:\n%s", s)
	}
	// Each app gets its own <app>-auth middleware.
	if !strings.Contains(s, "freecad-auth") {
		t.Error("freecad-auth missing after normalize")
	}
	if !strings.Contains(s, "orcaslicer-auth") {
		t.Error("orcaslicer-auth missing after normalize")
	}
	// All apps should now use CLOUD_APP_USER / CLOUD_APP_PASSWORD_HASH.
	if !strings.Contains(s, "${CLOUD_APP_USER}:${CLOUD_APP_PASSWORD_HASH}") {
		t.Error("CLOUD_APP creds missing after normalize")
	}
	// Warnings about both apps are expected (freecad had old per-app creds, orcaslicer borrowed site-auth).
	if len(warnings) < 2 {
		t.Errorf("expected at least 2 warnings, got %d: %v", len(warnings), warnings)
	}
	for _, w := range warnings {
		if !strings.Contains(w.String(), "CLOUD_APP_USER") {
			t.Errorf("warning should mention CLOUD_APP_USER: %s", w)
		}
	}
}

func TestValidateName(t *testing.T) {
	cases := []struct {
		name string
		ok   bool
	}{
		{"freecad", true},
		{"orcaslicer", true},
		{"my-app-2", true},
		{"", false},
		{"traefik", false},
		{"UPPER", false},
		{"has space", false},
		{"-leading", false},
	}
	for _, c := range cases {
		err := validateName(c.name)
		if (err == nil) != c.ok {
			t.Errorf("validateName(%q) ok=%v want %v (err=%v)", c.name, err == nil, c.ok, err)
		}
	}
}

func TestParseAuthMode(t *testing.T) {
	cases := []struct {
		in   string
		want AuthMode
		ok   bool
	}{
		{"enabled", AuthEnabled, true},
		{"none", AuthNone, true},
		{"", AuthNone, true},
		{"dedicated", AuthEnabled, true}, // legacy alias
		{"shared", AuthEnabled, true},   // legacy alias
		{"Enabled", AuthEnabled, true},
		{"bogus", AuthNone, false},
	}
	for _, c := range cases {
		got, ok := ParseAuthMode(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseAuthMode(%q) = %v,%v want %v,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestKeyOrderingPreserved(t *testing.T) {
	doc, err := Load(filepath.Join("testdata", "input-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	sm, _, err := doc.servicesMap()
	if err != nil {
		t.Fatal(err)
	}
	traefikSvc := serviceMapSlice(sm, "traefik")
	if traefikSvc == nil {
		t.Fatal("traefik service not found")
	}
	var keys []string
	for _, item := range traefikSvc {
		keys = append(keys, key(item.Key))
	}
	wantOrder := []string{"image", "container_name", "command", "ports", "volumes", "restart", "labels"}
	if len(keys) < len(wantOrder) {
		t.Fatalf("traefik has %d keys, want at least %d: %v", len(keys), len(wantOrder), keys)
	}
	for i, w := range wantOrder {
		if keys[i] != w {
			t.Errorf("traefik key[%d] = %q, want %q (keys: %v)", i, keys[i], w, keys)
		}
	}
}
