## Problem

<!-- What was broken or missing, and who is affected? -->

## Goal

<!-- What should be true after this change? -->

## Proposal

<!-- High-level approach and scope. Keep it focused. -->

## Verification

- [ ] `make ci` passes (or explain what could not run)
- [ ] For query / schema changes: `make compat` against a clean upstream DB
- [ ] Added or updated tests for behavior changes
- [ ] Updated docs when behavior, UI rules, or compatibility changed

## Screenshots

<!-- Required for UI or interaction changes: attach demo-data screenshots for desktop and narrow width; before/after is preferred. Write "N/A" with a reason if there is no UI impact. -->

## Scope

- [ ] Read-only for Multica; no write endpoints, upstream tokens, or business-table writes
- [ ] No secrets, real customer data, or internal URLs in code, tests, fixtures, or docs
- [ ] Stays within governance / observability for self-hosted Multica

<!-- Closes #123 (replace 123 with the issue number) -->
