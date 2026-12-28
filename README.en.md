# Multica Control Plane

English | [简体中文](README.md)

An open-source governance control plane for self-hosted [Multica](https://github.com/multica-ai/multica) (unofficial community project). It brings cross-workspace cost and usage, run and client status, access control, and audit logs into a read-only-by-default console.

> This project is not affiliated with Index Labs or the Multica team. It is built for the Multica ecosystem; Multica is a trademark of its respective owner.

## Screenshots

Overview and Ops monitor in demo mode (`DEMO_MODE=1`, built-in sample data):

![Overview](docs/screenshots/overview-en.png)

![Ops monitor](docs/screenshots/ops-en.png)

## Features

- **Cross-workspace observability**: overview, statistics (usage / errors), runs, workspaces, projects, members, agents, runtimes, and clients
- **Cost attribution**: 8 dimensions (member / agent / workspace / model / provider / project / squad / runtime), official pricing first with local pricing / aliases / excluded-from-pricing fallbacks
- **Governance and audit**: local admin accounts, API tokens, generic OIDC login, access list, admin / operator roles, unified audit log, and model pricing management
- **Operations helpers**: ops monitor (instance health / queues / data freshness / cross-dimension checks), client version governance, and daemon version snapshots
- **Delivery**: a single Go binary with an embedded React frontend plus a separate control-plane Postgres database; read-only by default and never writes Multica business tables
- **Bilingual UI**: Interface and API-returned copy in Simplified Chinese and English, selected from the browser language by default and switchable from the account menu

## Architecture

```
Browser ──HTTP :8091──▶ Multica Control Plane (single Go binary, embedded React UI)
                         ├── Control database (Postgres :5434): sessions / audit / access list / pricing
                         └── Multica read-only database: statistics, cost, and observability (read-only transaction / account / replica)
```

Frontend and backend are developed separately: `frontend/` (React 19 + Vite + Tailwind 4) and `cmd/`, `internal/` (Go). `make web` builds the frontend and embeds it into the single binary via `go:embed`.

## Quick start

### Docker Compose

```bash
cp .env.example .env.local
# Edit .env.local: set MULTICA_READ_DATABASE_URL, ADMIN_ACCOUNTS / OIDC, etc.
# Keep DEMO_MODE=1 to preview demo data without a real database.
docker compose up -d --build
# Open http://localhost:8091
```

### Local development (WSL2 Ubuntu / Linux)

Requirements: Go 1.25+, Node 24 (nvm recommended, see `.nvmrc`), GNU make, Docker (for the local control-plane database).

```bash
cp .env.example .env.local
make doctor        # check toolchain and ports
make demo          # auto-builds the frontend on first run; demo mode, no database: http://127.0.0.1:8091
make run           # start control-db (:5434) and run the service using .env.local
make ci            # gofmt / go vet / go test + frontend lint / typecheck / vitest / i18n check
```

If the embedded frontend is missing, `make demo` / `make run` run `make web` once automatically. When changing the frontend, run `make web` explicitly or use `cd frontend && npm run dev` (Vite proxies `/api` to 8091).

## Configuration

| Variable | Default / notes |
| --- | --- |
| `LISTEN_ADDR` | `:8091`, control-plane listen address |
| `DEMO_MODE` | `1` uses in-memory sample data without any database; forbidden in production |
| `MULTICA_READ_DATABASE_URL` | Multica read-only connection string (read-only account / replica / stable view); create a read-only account on the Multica database first |
| `CONTROL_DATABASE_URL` | Control-plane database connection string (default `postgres://control:control@127.0.0.1:5434/control?sslmode=disable`) |
| `ADMIN_ACCOUNTS` | Local admins, comma-separated `user:pass`; placeholder password `CHANGE_ME` is rejected when `APP_ENV=production`; prefer OIDC in production |
| `API_TOKEN` | Optional Bearer token for scripts / automation (admin equivalent; legacy name `DASHBOARD_TOKEN`) |
| `SESSION_SECRET` | Session signing secret; required and ≥32 characters when `APP_ENV=production` |
| `SESSION_TTL_HOURS` | Absolute session lifetime, default 12 hours |
| `APP_ENV` | `production` enforces a login method and strong `SESSION_SECRET` and forbids `DEMO_MODE` |
| `OIDC_ISSUER` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` | Generic OIDC login; enabled when all three are set (discovery at `{issuer}/.well-known/openid-configuration`, email via userinfo) |
| `OIDC_REDIRECT_URI` | Optional; defaults to `{current origin}/api/auth/oidc/callback` |
| `OIDC_ALLOWED_EMAILS` | Bootstrap allow-list for OIDC login; ongoing management lives on the Access list page (`access_user`) |
| `DASHBOARD_ADMIN_EMAILS` | OIDC emails granted the admin role (other allowed accounts are read-only operators) |
| `MULTICA_API_URL` | Optional Multica main service URL used only for health probes on the Ops monitor page, never for writes |
| `DB_READONLY_SESSION` | Default `true`: use read-only transactions against the Multica database |
| `LOG_LEVEL` / `LOG_FORMAT` | `info` / `text` (or `json`) |

## Login and roles

- There are two roles: **admin** (can modify governance data, pricing, and the access list) and **read-only operator** (can view statistics and the console only)
- Admin sources: `ADMIN_ACCOUNTS`, `API_TOKEN`, or an OIDC email in `DASHBOARD_ADMIN_EMAILS`
- OIDC login must also be on the access list: `OIDC_ALLOWED_EMAILS` ∪ control database `access_user`; when both are empty all OIDC logins are denied
- Sessions are stored in `dashboard_session` in the control database; the cookie contains only a random session ID plus an HMAC signature (HttpOnly / Secure / SameSite=Lax). Expired, logged-out, removed-from-list, or role-changed sessions are invalidated immediately
- Login, logout, export, and all admin writes are recorded in the unified `audit_log`

## Compatibility

Verified clean-upstream baseline: `multica-ai/multica` main @ `e9faee601dfc` (2026-12-24, migrations through `1045_wakeup_change_actor`, 200 public tables; the older `c35fd3a59` / migration 988 baseline also passed, and real-database integration was completed against the latest upstream; acceptance started on `c917fbce` and moved to the same-migration `e9faee60`).
Upstream releases frequently (the official README says it ships most weekdays; the latest release at patrol time was v0.17.3 / 2026-12-24), so this repository pins a verified commit baseline instead of chasing every commit. See [docs/compat-matrix.md](docs/compat-matrix.md) for the matrix, limitations, and upstream patrol notes. The control plane reads the Multica database schema; run `make compat` (needs the clean upstream database on port 5435) before upgrading upstream.

## Development commands

| Command | Notes |
| --- | --- |
| `make doctor` | Check toolchain, Node, Docker, and ports |
| `make demo` | Demo mode (in-memory data, no database) |
| `make run` | Start control-db (:5434) and the service (:8091, reads `.env.local`) |
| `make web` | Build the frontend into `cmd/controlplane/web` (build outputs are not committed) |
| `make build` | Build the frontend and produce `.bin/multica-control-plane` |
| `make ci` | Gate: gofmt / go vet / go test + frontend lint / typecheck / vitest / i18n check |
| `make compat-db` | Start the clean upstream Postgres on 127.0.0.1:5435 (fetch official source and run migrations) |
| `make compat` | Run read-only compatibility probes against `MULTICA_COMPAT_DSN` (default 5435) |

Frontend commands go through `./scripts/with-node.sh` to use the nvm Node version pinned in `.nvmrc`.

## Repository layout

```
cmd/controlplane/    process entry point, embeds the frontend
internal/
  api/               HTTP routes, sessions, RBAC, audit, pricing, access list, and observability handlers
  appdb/             control database: migrations, sessions, audit, pricing, access list
  config/            environment validation
  oidc/              generic OIDC client
  store/             read-only Multica queries (Postgres + Demo)
  usage/             token / cost calculation and pricing resolution
  applog/            structured logs, request_id, sensitive-data redaction
frontend/            React + Vite + TypeScript + Tailwind CSS 4
frontend/src/styles/tokens.css  design tokens (single style source)
deploy/compose.dev.yaml  dev control database / clean upstream database
compose.yaml         all-in-one Docker Compose deployment
docs/                architecture.md, DESIGN.md, compat-matrix.md, adr/
```

## Security notes

- Production (`APP_ENV=production`) requires a login method and a ≥32-character `SESSION_SECRET` or refuses to start; `DEMO_MODE=1` is forbidden
- Use a read-only account for the Multica database and enforce read-only transactions at the session level; point it at a read replica or stable view when possible
- The control plane exposes no write endpoints to Multica and holds no Multica admin tokens
- `/api/health` is unauthenticated and never returns raw database errors; all other `/api/*` routes require login by default
- Report security issues privately as described in [SECURITY.md](SECURITY.md)

## Contributing and feedback

Issues and PRs are welcome: read [CONTRIBUTING.md](CONTRIBUTING.md) first and use the templates to provide reproduction steps, control-plane version, and environment. UI changes should include demo-data screenshots for desktop and narrow widths. Report problems in Multica itself (server, desktop, CLI, daemon) to [multica-ai/multica](https://github.com/multica-ai/multica/issues); report vulnerabilities in this control plane privately per [SECURITY.md](SECURITY.md).

## License and acknowledgements

This project is licensed under the [Apache License 2.0](LICENSE). It is an independent companion project built on [Multica](https://github.com/multica-ai/multica) and does not bundle or run the Multica server/frontend; frontend design tokens and model pricing conventions are inspired by or derived from Multica (Multica License), with attribution in [NOTICE](NOTICE) and [third_party/multica/LICENSE](third_party/multica/LICENSE).
