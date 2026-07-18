# Cloud Apps

Self-hosted web applications behind Traefik reverse proxy.

## Quick Start

1. Copy `.env.example` to `.env`:
   ```bash
   cp .env.example .env
   ```

2. Generate password hashes:
   ```bash
   htpasswd -nb admin yourpassword | sed 's/\$/\$\$/g'
   ```

3. Update `.env` with your values:
   ```env
   BASE_DOMAIN=cloud-apps.example.com
   ACME_EMAIL=your-email@example.com
   TRAEFIK_DASHBOARD_USER=admin
   TRAEFIK_DASHBOARD_PASSWORD_HASH=<hash>
   FREECAD_USER=admin
   FREECAD_PASSWORD_HASH=<hash>
   ```

4. Start:
   ```bash
   docker compose up -d
   ```

## Access

- **FreeCAD**: https://freecad.cloud-apps.example.com
- **Traefik Dashboard**: https://traefik.cloud-apps.example.com

## Configuration

### DNS

Create a wildcard DNS record pointing to your server:
- `*.cloud-apps.example.com` → your server IP

Or create individual records:
- `freecad.cloud-apps.example.com`
- `traefik.cloud-apps.example.com`

## Adding Apps

Add new services to `docker-compose.yml`:

```yaml
  appname:
    image: some/image
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.appname.rule=Host(`appname.${BASE_DOMAIN}`)"
      - "traefik.http.routers.appname.entrypoints=websecure"
      - "traefik.http.routers.appname.tls.certresolver=myresolver"
      - "traefik.http.services.appname.loadbalancer.server.port=8080"
```

## Notes

- `insecureSkipVerify` is required for FreeCAD (self-signed certs)
- Config data persists in `./config`
- Let's Encrypt certs persist in `./letsencrypt`
