# Multica Control Plane

English | [简体中文](README.md) | [Project page](https://mryysh.github.io/multica-control-plane/)

A read-only governance console for self-hosted Multica. It provides cross-workspace usage and cost visibility, run and client monitoring, access control, model pricing, and audit logging.

> This is an independent community project, not affiliated with Index Labs or the Multica project. It does not use the Multica logo; Multica is a trademark of its respective owner.

## Screenshots

Demo mode (`DEMO_MODE=1`):

![Overview](docs/screenshots/overview-en.png)

![Ops monitor](docs/screenshots/ops-en.png)

## Features

- Cross-workspace visibility: overview, usage and errors, runs, workspaces, projects, members, agents, runtimes, clients
- Cost attribution across 8 dimensions (member, agent, workspace, model, provider, project, squad, runtime) with model prices, aliases, a not-priced list, and JSON batch import (includes an OpenRouter price-snapshot script)
- Governance and audit: local admins, access tokens, OIDC, access list, admin / read-only operator roles, unified audit log
- Operations: service health, task queue, data freshness, cross-dimension reconciliation
- Delivery: single Go binary with embedded React UI and a separate control-plane Postgres; read-only access to Multica
- Languages: Simplified Chinese and English

## Architecture

```
Browser ──HTTP :8091──▶ Multica Control Plane (Go binary, embedded React UI)
                           ├── Control DB (Postgres :5434): sessions / audit / access list / pricing
                           └── Multica read-only DB: usage, cost, and operational data
```

Frontend lives in `frontend/` (React 19, Vite, Tailwind CSS 4); backend lives in `cmd/` and `internal/` (Go). `make web` builds the UI into the embedded assets.

## Quick start

### Docker Compose

```bash
cp .env.example .env.local
# Demo mode starts as-is; for a real database configure MULTICA_READ_DATABASE_URL and ADMIN_ACCOUNTS or OIDC
docker compose up -d --build
# Open http://localhost:8091
```

To preview demo data without a database, keep `DEMO_MODE=1` in `.env.local`; demo mode requires no sign-in when no login method is configured.

### Local development (WSL2 Ubuntu / Linux)

Requirements: Go 1.27+, Node 24 (see `.nvmrc`, nvm recommended), GNU make, Docker.

```bash
cp .env.example .env.local
make doctor        # check toolchain and ports
make demo          # demo mode, builds the frontend on first run: http://127.0.0.1:8091
make run           # start control-db (:5434) and run the service
make ci            # gofmt / go vet / go test + frontend lint / typecheck / test / i18n
```

`make demo` and `make run` build the frontend automatically when embedded assets are missing. For frontend work use `make web` or `cd frontend && npm run dev` (Vite proxies `/api` to 8091).

## Configuration

| Variable | Notes |
| --- | --- |
| `LISTEN_ADDR` | Listen address, default `:8091` |
| `DEMO_MODE` | `1` enables in-memory demo data; rejected in production |
| `MULTICA_READ_DATABASE_URL` | Read-only Multica database URL |
| `CONTROL_DATABASE_URL` | Control-plane database URL, default `127.0.0.1:5434` |
| `ADMIN_ACCOUNTS` | Local admins as comma-separated `user:pass`; `CHANGE_ME` is rejected in production |
| `API_TOKEN` | Bearer access token (legacy alias `DASHBOARD_TOKEN`) |
| `SESSION_SECRET` | Session signing secret; required in production (32+ characters) |
| `SESSION_TTL_HOURS` | Session lifetime, default 12 hours |
| `APP_ENV` | `production` requires a login method and strong secret, and disables demo mode |
| `OIDC_ISSUER` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` | Generic OIDC login; enabled when all three are set |
| `OIDC_REDIRECT_URI` | OIDC callback URL; defaults to `{current origin}/api/auth/oidc/callback` |
| `OIDC_ALLOWED_EMAILS` | Initial OIDC access list |
| `DASHBOARD_ADMIN_EMAILS` | OIDC admin emails; other allowed accounts are read-only operators |
| `MULTICA_API_URL` | Optional; used only for the Ops monitor health probe |
| `DB_READONLY_SESSION` | Default `true`; enforces a read-only transaction on the Multica store |
| `LOG_LEVEL` / `LOG_FORMAT` | Logging level and format (`text` / `json`) |

## Model pricing and import

The console uses Multica's built-in official pricing first; the `model_price` / `model_price_alias` tables in the control database are only a fallback for models the official catalogue does not cover. On the Model pricing page you can add or edit prices, bind aliases, mark usage keys as not priced, or import a JSON snapshot.

The import file accepts `{"prices":[...]}` (a bare array is also accepted). Prices are in **USD per 1M tokens**; `key`, `input`, and `output` are required, `cache_read` and `cache_write` default to 0, and `is_free` is optional:

```json
{
  "prices": [
    {
      "key": "openai/gpt-5",
      "input": 1.25,
      "output": 10,
      "cache_read": 0.125,
      "cache_write": 0,
      "source": "openrouter"
    }
  ]
}
```

- Import overwrites existing rows by `key` and leaves unmentioned rows untouched. A model previously confirmed free keeps its free flag when imported prices are still all zero. Invalid rows are skipped and listed with a reason (`key_invalid` / `value_invalid` / `free_not_zero`).
- Before importing, the page previews how many rows will be added and updated. Imports and manual edits are written to the audit log and require an admin.
- The repository includes an OpenRouter price script that writes a snapshot in the same format:

```bash
go run ./scripts/gen-openrouter-prices -o prices.json
# restrict to specific vendors
go run ./scripts/gen-openrouter-prices -vendors openai,anthropic,google -o prices.json
```

Then open "Import prices" on the Model pricing page and select `prices.json`. The script converts OpenRouter's `/api/v1/models` prices into `vendor/model` keys with `source: "openrouter"`; they apply only to models not covered by the built-in official pricing.

## Access and sessions

- Roles: admin (governance writes) and read-only operator
- Admin sources: `ADMIN_ACCOUNTS`, `API_TOKEN`, or OIDC emails in `DASHBOARD_ADMIN_EMAILS`
- OIDC sign-in requires an access-list entry: `OIDC_ALLOWED_EMAILS` or control-plane `access_user`
- Sessions are stored in `dashboard_session`; the cookie carries a random session ID and HMAC signature (HttpOnly, SameSite=Lax, Secure over HTTPS). Sessions are revoked on sign-out, access-list removal, or role change.
- Sign-ins, sign-outs, exports, and governance writes are written to the audit log.

## Compatibility

Verified baseline: `multica-ai/multica` `v0.18.0` @ `6fa2e2ea96c5` (2026-12-28, migration `1062_browser_push_expires_idx`, 202 public tables). The console reads the Multica Postgres schema through read-only queries; run `make compat` before upgrading upstream. See [docs/compat-matrix.md](docs/compat-matrix.md).

## Development commands

| Command | Purpose |
| --- | --- |
| `make doctor` | Check toolchain, Node, Docker, and ports |
| `make demo` | Demo mode (in-memory data) |
| `make run` | Start control-db and run the service |
| `make web` | Build frontend into `cmd/controlplane/web` |
| `make build` | Build frontend and `.bin/multica-control-plane` |
| `make ci` | Gate: gofmt / go vet / go test + frontend lint / typecheck / test / i18n |
| `make compat-db` | Start the clean upstream database on `127.0.0.1:5435` |
| `make compat` | Run read-only compatibility probes against `MULTICA_COMPAT_DSN` |

Frontend commands run through `./scripts/with-node.sh` using the Node version from `.nvmrc`.

## Layout

```
cmd/controlplane/    process entrypoint, embeds frontend assets
internal/
  api/               HTTP routes, sessions, RBAC, audit, pricing, access list, observability
  appdb/             control DB: migrations, sessions, audit, pricing, access list
  config/            environment validation
  oidc/              OIDC client
  store/             Multica read-only queries and demo data
  usage/             token and cost calculation, pricing resolution
  applog/            structured logging, request IDs, redaction
frontend/            React + Vite + TypeScript + Tailwind CSS 4
frontend/src/styles/tokens.css  design tokens
deploy/compose.dev.yaml  development databases
compose.yaml         all-in-one deployment
docs/                architecture, design rules, compatibility matrix
scripts/             helper scripts (including gen-openrouter-prices)
```

## Security

- `APP_ENV=production` requires a login method and a `SESSION_SECRET` of at least 32 characters, and rejects `DEMO_MODE=1`
- Use a read-only Multica database account; read-only transactions are enforced by default
- The console has no write endpoints to Multica and holds no Multica admin token
- `/api/health` is public and never returns raw database errors; other `/api/*` routes require sign-in
- Report vulnerabilities privately per [SECURITY.md](SECURITY.md)

## Contributing

Issues and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first; UI changes should include demo-data screenshots (desktop and narrow width). Report Multica issues to [multica-ai/multica](https://github.com/multica-ai/multica/issues) and security issues per [SECURITY.md](SECURITY.md).

## License and notices

This project is licensed under the [Apache License 2.0](LICENSE). It is built for the [Multica](https://github.com/multica-ai/multica) ecosystem and does not bundle or run the Multica server or frontend. Frontend design tokens and pricing conventions reference Multica (Multica License); see [NOTICE](NOTICE) and [third_party/multica/LICENSE](third_party/multica/LICENSE).
