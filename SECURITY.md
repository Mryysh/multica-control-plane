# Security Policy

## Supported versions

Security fixes are applied to the latest code on `main`.

## Reporting a vulnerability

Do not open public issues for security problems. Use GitHub private vulnerability reporting (Security → Report a vulnerability) or contact the maintainer listed on the repository profile. Include:

- affected version or commit
- reproduction steps or proof of concept
- impact (data exposure, privilege escalation, etc.)

We will acknowledge reports and coordinate a fix and disclosure timeline.

## Security model

- Multica data is read through a read-only database account; the store enables a read-only transaction by default (`DB_READONLY_SESSION=true`).
- The console has no write endpoints to Multica and holds no Multica API token.
- `APP_ENV=production` requires a login method and a `SESSION_SECRET` of at least 32 characters, rejects placeholder credentials, and rejects `DEMO_MODE=1`.
- Session cookies are `HttpOnly`, `SameSite=Lax`, signed, and `Secure` behind HTTPS. Sessions are stored server-side and revoked on sign-out, access-list removal, or role change.
- Cookie-authenticated write requests must pass a same-origin `Origin` / `Referer` check against the request host; cross-site requests return 403. Bearer-token requests are unaffected.
- Secrets are provided through environment variables or a secret manager and are never sent to the browser.

Report Multica upstream issues to the upstream project. Reports about this project's handlers, session / CSRF handling, and read-only guarantees are welcome.
