> Part of [CODE_ISSUES.md](../CODE_ISSUES.md).

## Nice to have

### 20. [ ] Unused files, extra dependencies, and 47 KB of unnecessary client JS on static pages

- **Where:** `apps/main-web/components/ui/button.tsx:L1-53`, `apps/main-web/components/ui/empty.tsx:L1-96`, `apps/main-web/components/ui/not-found-page.tsx:L1-32`, `apps/main-web/proxy.ts:L9-13`, `apps/main-web/public/images/`, `apps/web-ui/src/components/block/common/row-column-action.tsx:L1-70`, `apps/web-ui/src/components/block/settings/billing/plan-editor-card.tsx:L21-28`, `packages/shared/package.json:L31-33`, `packages/shared/src/components/ui/button.tsx:L156,L161`
- **What this is:** Leftover code, assets, and dependencies across the three frontend packages.
- **Problem:** (a) In `apps/main-web`, `'use client'` on `button.tsx`/`empty.tsx`/`not-found-page.tsx` ships 47 KB of client JS on every static page, `radix-ui` (40+ packages) is used only for `Slot` in `button.tsx`, `public/images/mail-agent-{logo,thumbnail}.png` (854 KB) are unreferenced, and `proxy.ts` runs the Worker on every static request just for HTTP→HTTPS; (b) in `apps/web-ui`, `row-column-action.tsx` and several agent/org query wrappers are dead code, and `plan-editor-card.tsx` duplicates `formatRupiah`; (c) in `packages/shared`, `axios` is a runtime dependency despite only being `import type`, `FieldGroup` and `optionalNumber` are unused, `ui/button.tsx:156,161` has a broken `[[&_svg` Tailwind class, and `@heroui/react` is pulled in solely for one 6-digit OTP input (53 KB chunk).
- **Fix:** Remove `'use client'` and `radix-ui` from `apps/main-web`, delete the unused images and dead files/exports, move `axios` out of `dependencies` in `packages/shared` (and build/devtools packages to `devDependencies` in `apps/web-ui`), and fix the `[[&_svg` typo.
- **If we skip it:** Slower installs, heavier marketing/web-ui bundles, and dead code to maintain.
- **Status:** 🟡 **Partial.** Done: fixed `[[&_svg` typo, deleted `row-column-action.tsx` and the two unreferenced 854 KB images, `plan-editor-card.tsx` reuses `formatRupiah`. Still open: `'use client'`/`radix-ui` removal in `main-web`, moving `axios` and build packages to dev deps (needs a lockfile update), `proxy.ts`, `@heroui/react`, unused query wrappers/exports.

---

## Additional smaller verified findings (backlog)

16 smaller verified items omitted from the top 20 cap, tracked here so nothing is lost:

- [ ] `apps/web-ui/src/components/block/mail/mail-list.tsx:L390-411,L658-681` — Deleting the last mail on page `N > 1` strands the user on an empty page showing `26–25 of 25` with pagination hidden.
- [ ] `apps/web-ui/src/components/block/mail/agent-panel.tsx:L633-647` — `DraftsQueue` tracks only one pending draft ID (`deciding`), so approving Draft #2 while Draft #1 is in flight unlocks Draft #1's approve button.
- [x] `apps/api/internal/handlers/agent.go:L395-406` — **Fixed:** outcome now saved with `context.WithoutCancel`. `ApproveAction` calls `SetActionStatus(c.Context(), ...)` after SMTP send; if the client disconnected, the action stays stuck in `approved` instead of `done`/`failed`.
- [ ] `apps/api/internal/handlers/billing.go:L103-118`, `apps/api/internal/app/plan_catalog.go:L23-48` — `UpdatePlan` permits 0-IDR recurring plans (breaking checkout & renewal), and updating `pro_yearly` limits silently has no enforcement effect because `PlanForTier` stops at `pro_monthly`.
- [ ] `apps/api/internal/handlers/organization.go:L163-184,L209-211` — `DeletePermanently` logs `organization.purged` with the just-deleted `organization_id`, which always fails the FK check on `activity_logs` and drops the audit entry.
- [ ] `apps/api/internal/handlers/profile.go:L215-224` — `DeleteAccount` logs `ActivityAccountDeleted` right before `User.Purge` deletes all `activity_logs` rows for that `user_id`.
- [ ] `apps/api/internal/handlers/email_account.go:L85-142`, `apps/api/internal/handlers/organization.go:L108-119,L198-207` — Concurrent requests can race past `max_email_accounts` and `max_organizations` free-tier caps (needs per-user `pg_advisory_xact_lock`).
- [ ] `apps/api/internal/handlers/api_key.go:L70-80,L100-117` — `apiKeyHandler.List` performs N+1 `Organization.Get` queries (one per org-scoped key).
- [ ] `apps/main-web/app/integrations/page.tsx:L19` — Tells Outlook users they can connect with an app password, which `apps/api` rejects up front.
- [ ] `apps/main-web/app/page.tsx:L179-185,L345-351`, `apps/main-web/app/terms/page.tsx:L97-101` — FAQ, JSON-LD, and Terms still claim "free during early access / contact us for access", contradicting `/pricing` and open sign-up.
- [ ] `packages/shared/package.json:L6-8,L16`, `packages/shared/tsconfig.json:L7-9` — Subpath export `"./hooks/*": "./src/hooks/*.ts"` fails for `.tsx` hooks (`form.tsx`, `form-context.tsx`), and `#/*` alias is unused.
- [ ] `packages/shared/src/dtos/paginate.ts:L1,L8-13`, `packages/shared/src/lib/validation.ts:L20-24` — `PaginateSchema` is built at runtime but never exported/used; replacing with a plain type makes `optionalNumber` dead code too.
- [ ] `apps/web-ui/src/components/layout/sidebar/nav-user.tsx:L141-150` — `Account` and `Notifications` dropdown menu items have no click handler or `<Link>`.
- [ ] `apps/web-ui/src/components/layout/sidebar/account-filter.tsx:L50-60` — "All accounts" link still renders when Split Inbox is active and silently snaps back to account #1.
- [ ] `apps/web-ui/src/lib/api/queries/{agent,agent-bot,organization}.ts` — Unused query/service wrappers (`conversations`, `createConversation`, `deleteConversation`, `agentBots.get`, `organizations.get`).
- [x] **Fixed (deleted):** Unused Go symbols: `Provider.EmailFields` (`apps/api/internal/lib/mailoauth/mailoauth.go:L35`), unused `organizationID` param in `checkMailboxCap` (`apps/api/internal/handlers/email_account.go:L607`), `apperr.ErrForbidden` (`apps/api/internal/lib/apperr/apperr.go:L37`), and `Plan.Discounted` (`apps/api/internal/models/billing.go:L63`).
