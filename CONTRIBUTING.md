# Contributing

Thanks for contributing to Multica Control Plane.

## Development setup

Requirements: Go 1.27+, Node 24 (see `.nvmrc`; nvm recommended), GNU make, Docker for the local databases, and an upstream Multica checkout for compatibility work.

```bash
cp .env.example .env.local
make doctor
make demo          # demo data, no database required
make ci            # gofmt, go vet, go test, frontend lint/typecheck/test, i18n check
```

Frontend commands use `./scripts/with-node.sh` to load the Node version from `.nvmrc`.

## Issues

- Search existing issues before opening a new one. Use the bug report or feature request form.
- Include the control plane version or commit, deployment mode (real database or `DEMO_MODE=1`), and Multica upstream version when relevant. Redact logs, tokens, and customer data.
- Report Multica server, desktop, CLI, or daemon issues upstream: https://github.com/multica-ai/multica/issues.
- Report vulnerabilities privately per [SECURITY.md](SECURITY.md).

## Making a change

1. Open an issue to discuss larger changes first.
2. Branch from `main`: `feat/<topic>`, `fix/<topic>`, or `docs/<topic>`.
3. Keep changes focused. Update the relevant docs (`README.md`, `docs/DESIGN.md`, `docs/architecture.md`, `docs/compat-matrix.md`) when behavior or UI rules change.
4. Run `make ci`. For schema-affecting queries, run `make compat` against a clean upstream database on port 5435.
5. Open a pull request using the template with a short summary, verification output, and demo-data screenshots (desktop and narrow width) for UI changes.

## Pull requests

- Titles follow Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`). Fill in Problem, Goal, Proposal, and Verification.
- UI changes require demo-data screenshots at desktop and narrow widths.
- Maintainers squash-merge pull requests using the PR description as the commit message.
- Use `Closes #123` when applicable.

## Code guidelines

- Keep the console read-only for Multica: do not write Multica tables, add upstream write endpoints or tokens, or depend on non-upstream schema.
- Follow `frontend/src/styles/tokens.css` and `docs/DESIGN.md`; reuse shared components.
- UI copy must use `t()` from `frontend/src/i18n` with matching entries in `frontend/src/i18n/messages/en/*.ts`. Run `npm run i18n:check`.
- Use official upstream Chinese terms in UI copy and documentation: 工作区、项目、任务、智能体、小队、运行时、成员、技能. Do not introduce internal aliases.
- Backend text returned to the UI must have an English entry or rule in `internal/api/i18n_en.go` or `internal/api/i18n_en_ui.go`; demo-only strings belong in `demoEnglish`.
- Do not use Multica logo assets or imply official affiliation.
- Commit messages follow Conventional Commits.
- Do not commit secrets, real customer data, internal URLs, or internal identifiers in code, tests, fixtures, screenshots, or issues.
- Keep `docs/` limited to user- and contributor-facing material (architecture, design rules, compatibility matrix, screenshots, project page). Do not commit ADRs, meeting notes, scratch drafts, or other internal planning documents.

## Releases

Releases use `v0.x.y` tags. Run `make web` and `make ci` on the tagged commit, then build the binary and Docker image. Publishing is manual.

See [docs/architecture.md](docs/architecture.md) for architecture details.
