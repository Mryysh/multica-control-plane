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

## Making a change

1. Open an issue or discuss the use case first for larger changes.
2. Branch from `main`: `feat/<topic>`, `fix/<topic>`, `docs/<topic>`.
3. Keep changes focused; update docs (`README.md`, `docs/DESIGN.md`,
   `docs/architecture.md`, `docs/compat-matrix.md`) when behavior or UI rules change.
4. Run `make ci` and, for schema-affecting queries, `make compat` against a clean
   upstream database (port 5435).
5. Open a PR with a short summary, verification output, and screenshots for UI
   changes (demo data, desktop + narrow width).

## Code guidelines

- Control plane must stay **read-only** for Multica; never write Multica business
  tables, add upstream write endpoints/tokens, or depend on company-specific
  migrations/fields.
- Follow the single design system in `frontend/src/styles/tokens.css` and
  `docs/DESIGN.md`; use shared components and a page template instead of one-off
  styles.
- Commit messages follow Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`).
- Do not include secrets, real customer data, or internal URLs in commits,
  tests, fixtures, screenshots, or issues.

## Releases

Releases are tagged `v0.x.y`; release builds run `make web`, `make ci`, and
produce binaries / Docker images via GitHub Actions. See `docs/architecture.md`.
