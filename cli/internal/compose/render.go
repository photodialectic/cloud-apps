package compose

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
)

// appToMapSlice renders an App into an ordered yaml.MapSlice matching the
// canonical service layout:
//
//	image, container_name, environment, volumes, shm_size, restart, labels
//
// Labels are emitted in a stable order (enable, router.*, middleware+auth,
// service.*).
func appToMapSlice(a *App) yaml.MapSlice {
	env := []string{
		"PUID=" + strconv.Itoa(a.PUID),
		"PGID=" + strconv.Itoa(a.PGID),
		"TZ=" + a.TZ,
	}
	env = append(env, a.ExtraEnv...)

	vols := []string{a.ConfigVolume, a.DataVolume}
	vols = append(vols, a.ExtraVolumes...)

	svc := yaml.MapSlice{}
	svc = append(svc, yaml.MapItem{Key: "image", Value: a.Image})
	svc = append(svc, yaml.MapItem{Key: "container_name", Value: a.Name})
	svc = append(svc, yaml.MapItem{Key: "environment", Value: env})
	svc = append(svc, yaml.MapItem{Key: "volumes", Value: vols})
	if a.ShmSize != "" {
		svc = append(svc, yaml.MapItem{Key: "shm_size", Value: a.ShmSize})
	}
	svc = append(svc, yaml.MapItem{Key: "restart", Value: "unless-stopped"})
	svc = append(svc, yaml.MapItem{Key: "labels", Value: buildLabels(a)})
	return svc
}

// buildLabels returns the ordered Traefik label list for an app.
func buildLabels(a *App) []string {
	n := a.Name
	var labels []string
	labels = append(labels, "traefik.enable=true")
	labels = append(labels, fmt.Sprintf("traefik.http.routers.%s.rule=Host(`%s.${BASE_DOMAIN}`)", n, n))
	labels = append(labels, fmt.Sprintf("traefik.http.routers.%s.entrypoints=websecure", n))
	labels = append(labels, fmt.Sprintf("traefik.http.routers.%s.tls.certresolver=myresolver", n))

	var userKey, hashKey string
	if a.Auth == AuthEnabled {
		userKey = "${" + CloudAppUserKey + "}"
		hashKey = "${" + CloudAppHashKey + "}"
		labels = append(labels, fmt.Sprintf("traefik.http.routers.%s.middlewares=%s-auth", n, n))
		labels = append(labels, fmt.Sprintf("traefik.http.middlewares.%s-auth.basicauth.users=%s:%s", n, userKey, hashKey))
	}

	labels = append(labels, fmt.Sprintf("traefik.http.services.%s.loadbalancer.server.port=%d", n, a.Port))
	if a.Scheme != "" && a.Scheme != "http" {
		labels = append(labels, fmt.Sprintf("traefik.http.services.%s.loadbalancer.server.scheme=%s", n, a.Scheme))
	}
	if a.InsecureSkipVerify {
		labels = append(labels, fmt.Sprintf("traefik.http.services.%s.loadbalancer.serversTransport=insecureSkipVerify@file", n))
	}
	labels = append(labels, a.ExtraLabels...)
	return labels
}

// mapSliceToApp parses an existing service MapSlice into an App, detecting the
// auth mode from the Traefik labels. It populates the unexported coupling
// fields when the auth references a foreign app's env vars or a shared legacy
// middleware name (e.g. "site-auth").
func mapSliceToApp(name string, svc yaml.MapSlice) (*App, error) {
	a := &App{Name: name}

	for _, item := range svc {
		k := key(item.Key)
		switch k {
		case "image":
			a.Image = toString(item.Value)
		case "shm_size":
			a.ShmSize = toString(item.Value)
		case "environment":
			a.PUID, a.PGID, a.TZ, a.ExtraEnv = parseEnv(toStringSlice(item.Value))
		case "volumes":
			vs := toStringSlice(item.Value)
			if len(vs) > 0 {
				a.ConfigVolume = vs[0]
			}
			if len(vs) > 1 {
				a.DataVolume = vs[1]
			}
			if len(vs) > 2 {
				a.ExtraVolumes = append(a.ExtraVolumes, vs[2:]...)
			}
		case "labels":
			parseLabels(a, toStringSlice(item.Value))
		}
	}
	// Scheme/Port/InsecureSkipVerify were set inside parseLabels via service.* labels.
	return a, nil
}

// parseEnv extracts PUID/PGID/TZ from environment entries; the rest go to
// ExtraEnv.
func parseEnv(env []string) (puid, pgid int, tz string, extra []string) {
	puid, pgid, tz = 1000, 1000, "UTC"
	for _, e := range env {
		switch {
		case strings.HasPrefix(e, "PUID="):
			puid = atoiOr(e[len("PUID="):], 1000)
		case strings.HasPrefix(e, "PGID="):
			pgid = atoiOr(e[len("PGID="):], 1000)
		case strings.HasPrefix(e, "TZ="):
			tz = e[len("TZ="):]
		default:
			extra = append(extra, e)
		}
	}
	return
}

// parseLabels inspects traefik labels to recover Port, Scheme,
// InsecureSkipVerify, Auth, and detect coupling. It does not record the
// labels verbatim — re-rendering reproduces them from App fields.
func parseLabels(a *App, labels []string) {
	n := a.Name
	routerMW := ""
	authMWName := ""
	authUsers := ""
	for _, l := range labels {
		switch {
		case strings.HasPrefix(l, "traefik.http.routers."+n+".middlewares="):
			routerMW = strings.TrimPrefix(l, "traefik.http.routers."+n+".middlewares=")
		case strings.HasPrefix(l, "traefik.http.middlewares.") && strings.Contains(l, ".basicauth.users="):
			rest := strings.TrimPrefix(l, "traefik.http.middlewares.")
			// <mw>.basicauth.users=<u>:<h>
			if i := strings.Index(rest, ".basicauth.users="); i >= 0 {
				authMWName = rest[:i]
				authUsers = rest[i+len(".basicauth.users="):]
			}
		case strings.HasPrefix(l, "traefik.http.services."+n+".loadbalancer.server.port="):
			a.Port = atoiOr(strings.TrimPrefix(l, "traefik.http.services."+n+".loadbalancer.server.port="), 3001)
		case strings.HasPrefix(l, "traefik.http.services."+n+".loadbalancer.server.scheme="):
			a.Scheme = strings.TrimPrefix(l, "traefik.http.services."+n+".loadbalancer.server.scheme=")
		case strings.HasPrefix(l, "traefik.http.services."+n+".loadbalancer.serversTransport="):
			if strings.HasSuffix(l, "insecureSkipVerify@file") {
				a.InsecureSkipVerify = true
			}
		}
	}

	// Resolve auth mode.
	//   - CLOUD_APP_USER creds → AuthEnabled (canonical)
	//   - Any other creds (old per-app <APP>_USER, SHARED_AUTH_USER, foreign)
	//     → AuthEnabled + coupled flag (normalize will switch to CLOUD_APP_USER)
	//   - No local basicauth label but router references a middleware →
	//     borrowing another app's auth → AuthEnabled + coupled
	//   - Nothing → AuthNone
	if authUsers != "" {
		userCred := authUsers
		if i := strings.IndexByte(userCred, ':'); i >= 0 {
			userCred = userCred[:i]
		}
		if userCred == "${"+CloudAppUserKey+"}" {
			a.Auth = AuthEnabled
		} else {
			a.Auth = AuthEnabled
			a.coupled = true
			a.coupledMiddleware = authMWName
		}
		return
	}
	if routerMW != "" {
		a.Auth = AuthEnabled
		a.coupled = true
		a.coupledMiddleware = routerMW
		return
	}
	a.Auth = AuthNone
}

// atoiOr parses s as int, returning def on error.
func atoiOr(s string, def int) int {
	s = strings.TrimSpace(s)
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

// toString coerces a yaml scalar value to string.
func toString(v interface{}) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		return fmt.Sprint(v)
	}
}

// toStringSlice coerces a yaml sequence value to []string.
func toStringSlice(v interface{}) []string {
	if v == nil {
		return nil
	}
	if s, ok := v.([]interface{}); ok {
		out := make([]string, 0, len(s))
		for _, e := range s {
			out = append(out, toString(e))
		}
		return out
	}
	if s, ok := v.([]string); ok {
		return append([]string(nil), s...)
	}
	return nil
}
