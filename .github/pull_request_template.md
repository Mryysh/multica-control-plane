## Summary

<!-- What changed and why (link issue if any) -->

## Verification

- [ ] `make ci` passes (or explain what could not run)
- [ ] For query / schema changes: `make compat` against clean upstream DB

## UI checklist (if frontend changed)

- [ ] Uses design tokens from `frontend/src/styles/tokens.css` (no raw hex / palette colors / arbitrary font sizes)
- [ ] Uses shared components and one of the three page templates in `docs/DESIGN.md`
- [ ] Attached demo screenshots for desktop and narrow width
- [ ] Loading / empty / error states verified

## Scope

- [ ] Read-only for Multica; no write endpoints or upstream tokens
- [ ] No secrets / real customer data / internal URLs in code, tests, fixtures, or docs
