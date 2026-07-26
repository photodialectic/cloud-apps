# Cloud Apps

Self-hosted web applications behind Traefik reverse proxy.

## Quick Start

1. Copy `.env.example` to `.env`:
   ```bash
   cp .env.example .env
   ```

2. Generate password hashes:
   ```bash
   ./cloud-apps auth hash "yourpassword"
   ```

3. Update `.env` with your values:
   ```env
   BASE_DOMAIN=cloud-apps.example.com
   ACME_EMAIL=your-email@example.com
   TRAEFIK_DASHBOARD_USER=admin
   TRAEFIK_DASHBOARD_PASSWORD_HASH=<hash>
   CLOUD_APP_USER=admin
   CLOUD_APP_PASSWORD_HASH=<hash>
   ```

4. Start:
   ```bash
   docker compose up -d
   ```

After making CLI changes to app/config files, apply them with:

```bash
docker compose up -d
```

## CLI Usage

Use the root `./cloud-apps` wrapper to run the Go CLI in Docker (no host Go install needed).

```bash
./cloud-apps --help
```

The CLI edits `docker-compose.yml` and `.env` in place, and creates backups as `docker-compose.yml.bak` and `.env.bak`.

`./cloud-apps` does **not** build a host binary. It builds/runs a Docker image (`cloud-apps-cli:local`) and executes the CLI inside that container.

By default, commands auto-detect the project root by walking up to `docker-compose.yml` (or pass `--project /path/to/cloud-apps`).

### Common Commands

List apps:

```bash
./cloud-apps apps list
```

Add an app (flags or interactive form):

```bash
./cloud-apps apps add sonarr --port 8989 --scheme http --auth enabled
```

Edit an app:

```bash
./cloud-apps apps edit sonarr
```

Remove an app:

```bash
./cloud-apps apps remove sonarr
```

Normalize existing app services to canonical labels/middleware (useful when migrating from older `site-auth` or per-app auth setups):

```bash
./cloud-apps apps normalize --dry-run
./cloud-apps apps normalize
```

Read and write `.env` values:

```bash
./cloud-apps config list
./cloud-apps config get BASE_DOMAIN
./cloud-apps config set BASE_DOMAIN cloud-apps.example.com
```

`*_HASH` keys are **bcrypt-hashed from plaintext** automatically:

```bash
# hashes "secret123" and stores the $-doubled bcrypt hash
./cloud-apps config set CLOUD_APP_PASSWORD_HASH secret123

# already have a hash? skip hashing with --raw-hash
./cloud-apps config set CLOUD_APP_PASSWORD_HASH '$2b$10$...' --raw-hash
```

`config edit` (interactive) shows `*_HASH` fields as blank password prompts — type a new password to hash it, leave blank to keep the current value.

Generate a bcrypt hash ready for `.env` (`$` escaped for Compose):

```bash
./cloud-apps auth hash "yourpassword"
```

### Auth Modes

When adding/editing apps, `--auth` supports:

- `enabled`: app requires basic-auth using the shared `CLOUD_APP_USER` / `CLOUD_APP_PASSWORD_HASH` credentials (set once in `.env`, used by every auth-enabled app)
- `none`: no basic-auth middleware

Each app still gets its own `<app>-auth` Traefik middleware definition (so removing one app never breaks another's auth), but they all reference the same credentials — no more per-app users/passwords to manage.

The `apps add`/`apps edit` interactive forms include a password field that hashes your input and writes it straight to `CLOUD_APP_PASSWORD_HASH` in `.env`.

### Rebuilding the CLI Image

```bash
./cloud-apps build
```

Or force rebuild on next run:

```bash
CLOUD_APPS_REBUILD=1 ./cloud-apps apps list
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

## Notes

- `insecureSkipVerify` is required for FreeCAD (self-signed certs)
- Config data persists in `./config`
- Let's Encrypt certs persist in `./letsencrypt`
