# Codebase Audit — Code Issues

- **Date:** 2026-12-08
- **Branch:** `dev` (commit `861e521`)
- **Scope:** `apps/api`, `apps/web-ui`, `apps/main-web`, `packages/shared`
- **Method:** Ponytail audit (correctness, security, scale, test coverage, performance, lean)

**What this repo does:** Montara Mail Agent is an AI mail client for teams. A Go API (`apps/api`) syncs IMAP mailboxes, sends SMTP mail, runs AI classification/drafting and MCP (Model Context Protocol, a standard way for an AI to call outside tools) integrations, and bills users. A React web app (`apps/web-ui`) talks to that API using shared UI components (`packages/shared`), while `apps/main-web` is the public marketing site on Cloudflare Workers.

**Assumed load:** Hosted multi-tenant Cloud service with dozens to hundreds of concurrent users, 100–300 mailboxes syncing every 5 minutes across multiple API replicas, plus single-tenant self-hosted Community deployments.

---

## Findings

- [Must fix](code-issues/must-fix.md) — #1–#12, all fixed
- [Should fix](code-issues/should-fix.md) — #13–#19 (#19 partial)
- [Nice to have and backlog](code-issues/nice-to-have.md) — #20 (partial) and 16 smaller items

---

## Fix log (2026-12-08)

- **Fixed:** #1–#18, plus backlog items `ApproveAction` status context and unused Go symbols.
- **Partial:** #19 (JS test runner + first tests; Go billing tests pending), #20 (small cleanups; dependency moves pending).
- **Found while testing, fixed:** `PUT /organizations/:id/restore` checked the plan cap before membership, so a non-member got 403 instead of 404.
- **Verification:** `go test ./...` with `TEST_DB_DSN` (integration suite green), `bun run typecheck`, `bun run lint`, `bun run format:check`, `bun run test`.
- **Deploy note:** run migration `0022_sync_indexes` (adds a unique index on `agent_drafts.mail_id`; older duplicate drafts keep their text but lose the mail link).

## Summary

- **Verdict:** Not yet safe for multi-tenant Cloud scale—fix the API validator bypass (#1), TOTP/OIDC auth holes (#2–#3), broken auto-drafter/forwarder/sync (#4–#7), and replica locking (#9) first.
- **Lean:** -~300 lines, -854 KB static assets, -47 KB client JS on `main-web`, and -2 to -3 dependencies possible (`radix-ui` in `apps/main-web`, runtime `axios` and optionally `@heroui/react` in `packages/shared`).
- **Not checked:** Did not execute Go integration tests (requires Postgres `TEST_DB_DSN`), did not run `apps/main-web` build, and scanned (rather than read line-by-line) standard shadcn/Radix UI wrapper files in `packages/shared/src/components/ui/` plus pure DTO/model type files in `apps/web-ui/src/lib/api/{models,dtos,services/types}/` and `apps/docs/` (out of requested scope).
