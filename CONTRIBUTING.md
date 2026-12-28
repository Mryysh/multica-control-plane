# Contributing

Thanks for helping improve Multica Control Plane.

## Development setup

Prerequisites: Go 1.25+, Node 24 (use `.nvmrc` / nvm), GNU make, Docker (for
local Postgres), and a self-hosted Multica upstream checkout for compatibility work.

```bash
# in WSL2 Ubuntu or Linux (avoid /mnt on Windows for builds)
cp .env.example .env.local
make doctor
make demo          # demo data, no database needed
make ci            # gofmt, go vet, go test, frontend lint/typecheck/vitest
```

Frontend commands go through `./scripts/with-node.sh`, which loads nvm Node
from `.nvmrc` and rejects Windows Node under `/mnt/*`.

## Issues

- Search existing issues first, then use the bug report or feature request form.
- Include the control plane version/commit, deployment mode (self-hosted real database vs. `DEMO_MODE=1`), and the Multica upstream version when relevant. Keep logs, tokens, and customer data redacted.
- UI problems are much easier to reproduce with screenshots or recordings; use demo data.
- This repository covers only the control plane. Report bugs or feature requests in Multica itself (server, desktop, mobile, CLI, daemon) to https://github.com/multica-ai/multica/issues.
- Report security vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## Making a change

1. Open an issue or discuss the use case first for larger changes.
2. Branch from `main`: `feat/<topic>`, `fix/<topic>`, `docs/<topic>`.
3. Keep changes focused; update docs (`README.md`, `docs/DESIGN.md`,
   `docs/architecture.md`, `docs/compat-matrix.md`) when behavior or UI rules change.
4. Run `make ci` and, for schema-affecting queries, `make compat` against a clean
   upstream database (port 5435).
5. Open a PR using the pull request template with a short summary, verification
   output, and screenshots for UI changes (demo data, desktop + narrow width).

## Pull requests

- PR titles follow Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`); fill in the Problem, Goal, Proposal, and Verification sections of the template.
- UI or interaction changes must include demo-data screenshots (desktop + narrow width); UI PRs without screenshots are not ready for review.
- Maintainers squash-merge PRs, using the PR description as the commit message; credit co-authors in commits when needed.
- Link the issue with a `Closes #123` line when applicable.

## Code guidelines

- Control plane must stay **read-only** for Multica; never write Multica business
  tables, add upstream write endpoints/tokens, or depend on company-specific
  migrations/fields.
- Follow the single design system in `frontend/src/styles/tokens.css` and
  `docs/DESIGN.md`; use shared components and a page template instead of one-off
  styles.
- All UI copy must go through `t()` from `frontend/src/i18n` with matching entries in `frontend/src/i18n/messages/en/*.ts` (Simplified Chinese is the source language); run `npm run i18n:check` (also part of `make ci`). Do not translate user data, model IDs, or product/protocol names.
- Backend copy returned to the UI (errors, labels, status text, Ops summaries) must have an English entry or rule in `internal/api/i18n_en.go` / `internal/api/i18n_en_ui.go`; demo-only sample strings belong in `demoEnglish` so real data is never rewritten. Frontend requests send `Accept-Language` and the backend defaults to `zh-CN`.
- Commit messages follow Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`).
- Do not include secrets, real customer data, or internal URLs in commits,
  tests, fixtures, screenshots, or issues.

## Releases

Releases are tagged `v0.x.y`. Release builds run `make web`, `make ci`, and
produce the single binary and Docker image from the tagged commit. Publishing is
handled manually until a release workflow is added. See `docs/architecture.md`.
