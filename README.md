# Undie — Code Quality Platform in Go (`gowok`) & Vue 3

A full-featured code quality and static analysis platform built in **Go** (using [gowok](https://github.com/gowok/gowok) + `pgx`), **PostgreSQL**, and **Vue 3 + TypeScript + Tailwind CSS**.

## Architecture

- **Go Server (`backend/cmd/server`)**: Built with `github.com/gowok/gowok` (`Web` HTTP server, lifecycle hooks, health checks) and `pgxpool`. Exposes Undie REST APIs under `/api/*` and embeds the asynchronous **Compute Engine (`internal/ce`)** worker pool using PostgreSQL `FOR UPDATE SKIP LOCKED`.
- **Compute Engine (`backend/internal/ce`)**: Ingests analysis bundles and SARIF 2.1.0 reports, auto-discovers rules, applies Quality Profile rule overrides/activations, reconciles issue lifecycles by fingerprint, computes project/file measures & A–E ratings, evaluates Quality Gates, and dispatches HMAC-signed Webhooks.
- **CLI Scanner (`backend/cmd/scanner`)**: Zero built-in analyzers — collects repository source snapshots for the Code Viewer and ingests external **SARIF 2.1.0** (`-sarif`) or generic JSON issue reports (`-issues`) from tools like `golangci-lint`, `gosec`, `eslint`, `semgrep`, or `trivy`.
- **Vue 3 Frontend (`frontend/`)**: Vite + TypeScript + Tailwind CSS dashboard with Projects, Overview, Issues Explorer + inline Code Viewer, Security Hotspots review, Quality Gates, Quality Profiles, Rules, Webhooks & Delivery logs, Background Tasks, and API Token management.

## Quick Start

1. **Start PostgreSQL & run migrations**:
   ```bash
   docker compose up -d
   make migrate-up
   ```

2. **Start the Go backend (`gowok`)**:
   ```bash
   make run-server
   ```
   Default bootstrap login: `admin` / `admin` (override via `DEFAULT_ADMIN_PASSWORD`).

3. **Start the Vue frontend**:
   ```bash
   cd frontend && pnpm dev
   ```
   Open http://localhost:5173.

4. **Run the CLI scanner with a SARIF report**:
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

## GitHub Actions

Use the composite action defined in [`action.yml`](action.yml) in any workflow:

```yaml
- uses: actions/checkout@v4
  with:
    fetch-depth: 0

- id: undie
  uses: your-org/undie@main
  with:
    server: ${{ vars.UNDIE_HOST_URL }}
    token: ${{ secrets.UNDIE_TOKEN }}
    sarif: golangci.sarif
    coverprofile: coverage.out
```

When running in GitHub Actions, `undie-scanner` automatically:
- Infers `-project`, `-branch`, `-revision`, `-pr`, and `-pr-target` from `GITHUB_REPOSITORY`, `GITHUB_REF`, `GITHUB_HEAD_REF`, `GITHUB_BASE_REF`, `GITHUB_SHA`, and `GITHUB_EVENT_PATH`.
- Writes `quality_gate_status`, `task_id`, and `project_url` to `$GITHUB_OUTPUT`.
- Appends a Markdown Quality Gate breakdown to `$GITHUB_STEP_SUMMARY` and emits GitHub workflow annotations (`::warning` / `::error`) on findings and failed gate conditions (disable with `-annotations=false` or `fail-on-gate: 'false'`).

## Deploy with Docker (GHCR)

Multi-architecture images (`linux/amd64`, `linux/arm64`) are published by [docker.yml](.github/workflows/docker.yml) to GitHub Container Registry (`ghcr.io`):

```bash
AUTH_SECRET="$(openssl rand -hex 32)" \
POSTGRES_PASSWORD="strong_pg_password" \
docker compose -f docker-compose.deploy.yml up -d
```

Or run the server container directly against an existing PostgreSQL instance (`undie-server` automatically applies database migrations on startup):

```bash
docker run -d --name undie \
  -p 9000:9000 \
  -e DATABASE_URL="postgres://user:pass@host:5432/undie?sslmode=disable" \
  -e AUTH_SECRET="$(openssl rand -hex 32)" \
  ghcr.io/robi-fdcdentalclinic/undie:latest
```

When terminating HTTPS in front of Undie (Nginx, Caddy, Traefik, Cloudflare), forward `X-Forwarded-Proto: https` and `X-Forwarded-Host` so OAuth2/OIDC callbacks resolve your external HTTPS domain automatically.
