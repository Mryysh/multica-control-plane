# Security Policy

## Supported versions

Only the latest code on `main` receives security fixes. Public releases are cut after maintainer acceptance.

## Reporting a vulnerability

Please do not open public issues for security problems. Use GitHub's private
vulnerability reporting (Security → Report a vulnerability) on this repository,
or contact the maintainer listed on the repository profile. Include:

- affected version / commit
- reproduction steps or proof of concept
- impact (data exposure, privilege escalation, etc.)

We aim to acknowledge reports within a few days and will coordinate a fix and
disclosure timeline with you.

## Security model & safe defaults

- Business data is read from Multica via a **read-only database account**; the
  Go store sets a read-only transaction by default (`DB_READONLY_SESSION=true`).
- The control plane never writes to Multica: it provides no write endpoints and
  holds no Multica API token.
- `APP_ENV=production` requires a login method and a >=32 char `SESSION_SECRET`,
  and rejects `DEMO_MODE=1`.
- Session cookies are `HttpOnly`, `SameSite=Lax`, signed, and `Secure` behind
  HTTPS (`X-Forwarded-Proto`). Sessions are server-side and revoked on logout,
  access-list removal, or role change.
- Cookie-authenticated state-changing requests (`POST`/`PUT`/`PATCH`/`DELETE`)
  must pass a same-origin `Origin`/`Referer` check against the request host
  (including `X-Forwarded-Host`); cross-site requests are rejected with 403.
  Bearer-token requests are not affected.
- Secrets (OIDC client secret, `SESSION_SECRET`, database passwords) must be
  provided through environment variables or a secret manager and are never
  sent to the browser.

## Out of scope / hardening ideas

Issues in Multica itself should be reported to the upstream project. For this
project we welcome reports about our handlers, session/CSRF handling, and
read-only guarantees.
