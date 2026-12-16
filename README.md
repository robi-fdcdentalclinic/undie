# Undie — Code Quality Platform in Go (`gowok`) & Vue 3

A self-hosted code quality and static analysis platform built with **Go** ([gowok](https://github.com/gowok/gowok) + `pgx`), **PostgreSQL**, and **Vue 3 + TypeScript + Tailwind CSS + shadcn-vue**.

## Architecture

- **Server (`backend/cmd/server`)**: Built with `github.com/gowok/gowok` and `pgxpool`. Serves the embedded Vue 3 SPA, REST APIs under `/api/*`, automatic database migrations, and the **Compute Engine (`internal/ce`)** worker pool using PostgreSQL `FOR UPDATE SKIP LOCKED`.
- **Compute Engine (`backend/internal/ce`)**: Ingests source bundles, SARIF 2.1.0, and coverage profiles (`go`, `lcov`, `cobertura`), reconciles issues by fingerprint across branches/PRs, computes complexity/duplication/A–E ratings, evaluates Quality Gates, sends PR decorations, and delivers HMAC-signed webhooks.
- **CLI Scanner (`backend/cmd/scanner`)**: Zero built-in analyzers — collects source snapshots and ingests reports from `golangci-lint`, `gosec`, `eslint`, `semgrep`, `trivy`, etc.

---

## Deploying in Production (Docker Compose — Recommended)

Every container image (`linux/amd64`, `linux/arm64`) bundles the web UI, server binary, scanner binary, and SQL migrations — **migrations run automatically on startup**.

### 1. Get the deployment compose file

```bash
mkdir -p undie && cd undie
curl -fsSL -O https://raw.githubusercontent.com/robi-fdcdentalclinic/undie/master/docker-compose.deploy.yml
```

*(Or use the [`docker-compose.deploy.yml`](docker-compose.deploy.yml) in a cloned repository.)*

### 2. Create your `.env` file

Generate strong random secrets and set the URL where users will open Undie (`CORS_ORIGINS`):

```bash
cat > .env <<EOF
POSTGRES_PASSWORD=$(openssl rand -hex 24)
AUTH_SECRET=$(openssl rand -hex 32)
DEFAULT_ADMIN_PASSWORD=change-this-admin-password

# Local/IP access (replace with https://undie.example.com when behind HTTPS)
CORS_ORIGINS=http://localhost:9000
UNDIE_PORT=9000
CE_WORKERS=2
EOF
```

> **Important:** `AUTH_SECRET` is mandatory in production (`UNDIE_ENV=production`) — the server will refuse to start with the dev default secret. Also change `DEFAULT_ADMIN_PASSWORD` before first startup (or update it in the UI right after signing in).

### 3. Start Undie

```bash
docker compose -f docker-compose.deploy.yml up -d
```

Verify it is healthy:

```bash
curl -fsS http://localhost:9000/api/system/status
```

Open **http://localhost:9000** (or your configured domain) and sign in with:
- **Username:** `admin`
- **Password:** the `DEFAULT_ADMIN_PASSWORD` you set in `.env` (defaults to `admin` if omitted)

### Upgrading & Operations

```bash
# Pull the latest image and recreate the server container (migrations run automatically)
docker compose -f docker-compose.deploy.yml pull
docker compose -f docker-compose.deploy.yml up -d

# Follow server logs
docker compose -f docker-compose.deploy.yml logs -f undie
```

---

## Alternative Deployment Options

### Existing PostgreSQL Database (`docker run`)

If you already manage PostgreSQL 16+ externally:

```bash
docker run -d --name undie --restart unless-stopped \
  -p 9000:9000 \
  -e DATABASE_URL="postgres://user:pass@db-host:5432/undie?sslmode=require" \
  -e AUTH_SECRET="$(openssl rand -hex 32)" \
  -e DEFAULT_ADMIN_PASSWORD="change-me" \
  -e CORS_ORIGINS="https://undie.example.com" \
  ghcr.io/robi-fdcdentalclinic/undie:latest
```

### Build a Single Binary (Without Docker)

Build `bin/undie-server` (with the Vue frontend embedded) and `bin/undie-scanner`:

```bash
make build-prod
UNDIE_ENV=production \
AUTH_SECRET="$(openssl rand -hex 32)" \
DATABASE_URL="postgres://undie:password@127.0.0.1:5432/undie?sslmode=disable" \
CORS_ORIGINS="https://undie.example.com" \
MIGRATIONS_DIR=./migrations \
./bin/undie-server
```

---

## Exposing Behind HTTPS (Reverse Proxy)

When serving Undie publicly over HTTPS:
1. Add your public origin to `CORS_ORIGINS` (e.g. `CORS_ORIGINS=https://undie.example.com`).
2. Forward `Host`, `X-Forwarded-Proto`, and `X-Forwarded-Host` so OAuth2/OIDC callbacks resolve your external `https://` URL automatically.
3. Disable response buffering for `/api/ce/events` (SSE live task updates) and allow at least `32m` request bodies for scanner uploads.

### Caddy (Automatic Let's Encrypt HTTPS)

```caddyfile
undie.example.com {
    reverse_proxy 127.0.0.1:9000
}
```

*(Caddy automatically sets `X-Forwarded-Proto`, `X-Forwarded-Host`, and streams SSE without extra tuning.)*

### Nginx

```nginx
server {
    listen 443 ssl http2;
    server_name undie.example.com;

    ssl_certificate     /etc/letsencrypt/live/undie.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/undie.example.com/privkey.pem;

    client_max_body_size 32m;

    location /api/ce/events {
        proxy_pass http://127.0.0.1:9000;
        proxy_http_version 1.1;
        proxy_buffering off;
        proxy_cache off;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $http_host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }

    location / {
        proxy_pass http://127.0.0.1:9000;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $http_host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

---

## Configuration Reference

| Variable | Default | Description |
|---|---|---|
| `UNDIE_ENV` | `development` (`production` in Docker) | Enforces non-default `AUTH_SECRET` when set to `production` |
| `DATABASE_URL` | `postgres://undie:undie_dev_password@localhost:5433/undie?sslmode=disable` | PostgreSQL connection string |
| `READ_DATABASE_URL` | *(empty)* | Optional PostgreSQL read-replica URL for dashboard, issue, and history queries |
| `HTTP_ADDR` | `:9000` | Listen address (`:port` or `host:port`) |
| `AUTH_SECRET` | Dev-only fallback | Random secret used to sign JWTs & encrypt OAuth secrets |
| `DEFAULT_ADMIN_PASSWORD` | `admin` | Initial password created for `admin` on first bootstrap |
| `CORS_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` | Comma-separated allowed browser origins |
| `CE_WORKERS` | `2` | Background Compute Engine worker goroutines (`1`–`32`) |
| `CACHE_ENABLED` | `true` | Enables in-memory response caching (`false` to disable) |
| `MIGRATIONS_DIR` | `./migrations` (auto-detected) | Path to `migrations/*.up.sql` files |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | *(empty)* | Optional OTLP gRPC endpoint for OpenTelemetry tracing |
| `OTEL_LOCAL_STDOUT` | `false` | Set `true` to print OpenTelemetry spans to stdout |

---

## Local Development

Start PostgreSQL, run migrations, and launch both the auto-reloading Go backend (`air` or `go run`) and Vite dev server with one command:

```bash
make up
```

Then open **http://localhost:5173**. *(Local Docker Compose binds PostgreSQL on port `5433` to avoid conflicting with an existing local PostgreSQL instance on `5432`.)*

Run the CLI scanner manually against your local server:

```bash
make build-scanner
./bin/undie-scanner \
  -server http://localhost:9000 \
  -token sqt_your_token_here \
  -project demo-app \
  -name "Demo App" \
  -sources . \
  -sarif examples/sample.sarif \
  -coverage 84.5
```

---

## GitHub Actions CI Scanning

Use the composite action defined in [`action.yml`](action.yml) in any workflow:

```yaml
- uses: actions/checkout@v4
  with:
    fetch-depth: 0

- id: undie
  uses: robi-fdcdentalclinic/undie@master
  with:
    server: ${{ vars.UNDIE_HOST_URL }}
    token: ${{ secrets.UNDIE_TOKEN }}
    sarif: golangci.sarif
    coverprofile: coverage.out
```

When running in GitHub Actions, `undie-scanner` automatically:
- Infers `-project`, `-branch`, `-revision`, `-pr`, and `-pr-target` from GitHub environment variables.
- Writes `quality_gate_status`, `task_id`, and `project_url` to `$GITHUB_OUTPUT`.
- Appends a Markdown Quality Gate breakdown to `$GITHUB_STEP_SUMMARY` and emits workflow annotations (`::warning` / `::error`) on findings and failed gate conditions (disable with `-annotations=false` or `fail-on-gate: 'false'`).

---

## MCP Server, VEX & Translations

- **MCP Server**: `POST /api/mcp` exposes JSON-RPC 2.0 tools (`list_projects`, `search_issues`, `get_quality_gate_status`, `get_cwe_top25`) backed by RFC 9728 / RFC 8414 OAuth metadata (`/.well-known/oauth-protected-resource`, `/.well-known/oauth-authorization-server`), `/api/mcp/register`, and `/api/mcp/token`.
- **CycloneDX 1.7 VEX**: `GET /api/reports/vex?project=<key>&branch=<branch>` exports a CycloneDX 1.7 VEX document from SCA alerts.
- **UI Translations**: Locale dictionaries live in [`frontend/src/i18n/index.ts`](frontend/src/i18n/index.ts). To add or update a language, add a `Locale` key and translate the message keys in `messages`, then run `pnpm test` in `frontend/`.
