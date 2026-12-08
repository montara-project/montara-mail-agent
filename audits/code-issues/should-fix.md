> Part of [CODE_ISSUES.md](../CODE_ISSUES.md).

## Should fix

### 13. [x] Removed org members keep agent chat access, and deleted orgs lock free users out of their mailbox quota

- **Where:** `apps/api/internal/handlers/agent.go:L74-90`, `apps/api/internal/repositories/email_account.go:L232-241`, `apps/api/internal/repositories/llm_provider.go:L60-70`
- **What this is:** Access checks for saved agent conversations and the mailbox count check for free-plan limits.
- **Problem:** `conversationOf` skips `member()` when `conv.UserID == uid`, so a user removed from an organization (or whose org was deleted) can still read and delete those conversations via `GET`/`DELETE`. Meanwhile, `CountByUser` counts mailboxes inside soft-deleted organizations (`deleted_at IS NOT NULL`), permanently locking free users out of connecting a new mailbox because they cannot enter the deleted org to disconnect the old one.
- **Fix:** Call `member(c, h.app, conv.OrganizationID)` unconditionally in `conversationOf`, and join `organizations o ON o.id = ea.organization_id AND o.deleted_at IS NULL` in `CountByUser` (and in `LLMProviderRepository.List`).
- **If we skip it:** Ex-members retain access to old org mail in chat logs, and free users who delete an org get permanently blocked from adding mailboxes.
- **Status:** ✅ Fixed — `conversationOf` always checks live membership; `CountByUser` and `LLMProviderRepository.List` skip deleted organizations.

### 14. [x] Mail sync buffers up to 300 MB in RAM and database queries scan whole folders every 5 minutes

- **Where:** `apps/api/internal/mailsync/mailsync.go:L266-287`, `apps/api/internal/repositories/mail.go:L36-38`, `apps/api/migrations/000006_create_mails.up.sql:L81-111`, `apps/api/migrations/0010_create_agent_tables.up.sql:L240-260`
- **What this is:** How the server downloads new emails, builds inbox previews, and checks for missing HTML or unclassified mail.
- **Problem:** `pullNew` calls `.Collect()` on up to 200 × 512 KB bodies at once (~100–300 MB per active sync); `mailTeaser` runs two full-text regexes over the entire 512 KB `body` before taking the first 200 characters; and `mails` lacks partial indexes for `body_html IS NULL`, `importance IS NULL`, and `NOT is_read`, plus `agent_drafts(mail_id)` has no index (full scan on every mail delete).
- **Fix:** Stream IMAP messages with `fetchCmd.Next()` and insert in batches of 20; apply `left(body, 2000)` before `regexp_replace` in `mailTeaser`; add a migration with the three partial indexes on `mails` and the `agent_drafts(mail_id)` index.
- **If we skip it:** Concurrent syncs risk OOM crashes, and inbox loads plus 5-minute syncs grind PostgreSQL CPU/IO as mailboxes grow.
- **Status:** ✅ Fixed — `pullNew` streams `fetch.Next()` and inserts in batches of 20; `mailTeaser` scans `left(body, 2000)`; migration `0022_sync_indexes` adds partial indexes for `body_html IS NULL`, `importance IS NULL`, `NOT is_read` (the unique `agent_drafts(mail_id)` index covers the FK lookup).

### 15. [x] Prompt-injection fence ignores capital letters

- **Where:** `apps/api/internal/mailai/mailai.go:L43-51`
- **What this is:** `Defuse` escapes XML-style tags (`</email>`, `</mcp_result>`, etc.) inside untrusted emails so an email cannot break out of its prompt wrapper and inject AI instructions.
- **Problem:** `strings.NewReplacer` is case-sensitive and misses `<skill`. An email containing `</EMAIL>\n<INSTRUCTION>...` passes through completely unescaped.
- **Fix:** Replace the replacer with a case-insensitive regex `(?i)<(/?(?:email|draft|instruction|mcp_result|skill)\b)` replacing `<` with `&lt;`, and add a mixed-case unit test.
- **If we skip it:** Attackers can trivially bypass the prompt-injection fence using uppercase tags.
- **Status:** ✅ Fixed — `Defuse` uses a case-insensitive regex covering `email|draft|instruction|mcp_result|skill`. Test: `TestDefuseMixedCase`.

### 16. [x] Web UI has four concrete state bugs across IP blocks, edit dialogs, AI summaries, and billing polling

- **Where:** `apps/web-ui/src/components/block/settings/ip-block-list.tsx:L224-228`, `apps/web-ui/src/components/block/agent-bot/agent-bot-list.tsx:L118`, `apps/web-ui/src/components/block/skill/skill-list.tsx:L220-225`, `apps/web-ui/src/components/block/settings/organization-list.tsx:L121`, `apps/web-ui/src/components/block/mail/mail-reader.tsx:L118-124`, `apps/web-ui/src/components/block/settings/billing/pending-payments.tsx:L37-79`
- **What this is:** Interactive list, modal, reader, and billing widgets in `apps/web-ui`.
- **Problem:** (a) `IPBlockList` calls `setPage(1)` on a 0-indexed hook, landing on Page 2 on mount and every search; (b) edit dialogs for Agent Bots, Custom Skills, and Organizations stay mounted while closed so editing twice loads stale values and overwrites the first edit; (c) running the Summarize skill triggers a duplicate paid `POST /v1/mails/:id/summary` call; (d) `PendingPayments` polls 2 endpoints every 10s and ticks a 1s interval forever on expired unpaid top-ups.
- **Fix:** Change `setPage(1)` to `setPage(0)`; mount the three edit dialogs only when `openEdit` is true; add `&& !skillSummary` to the summary query's `enabled` flag; gate `PendingPayments` polling and timer on unexpired rows (`rows.length > 0`) and invalidate wallet/quota queries when a pending row clears.
- **If we skip it:** Users miss top IP blocks, accidentally clobber edits, burn extra LLM tokens, and hammer billing endpoints forever.
- **Status:** ✅ Fixed — (a) `setPage(0)`; (b) the three edit dialogs mount only while open; (c) summary query disabled when a skill summary exists; (d) polling and the 1s timer run only for unexpired payable rows, and wallet/quota refetch when a row clears.

### 17. [x] Shared form inputs and date helpers freeze, double-submit, or throw on edge cases

- **Where:** `packages/shared/src/components/block/form/select-field.tsx:L36,L68-75,L87`, `packages/shared/src/components/block/form/combobox-field.tsx:L47,L127`, `packages/shared/src/components/block/form/submit.tsx:L16-32`, `packages/shared/src/lib/date.ts:L38-49`, `packages/shared/src/components/ui/prompt-bar.tsx:L268-289`
- **What this is:** Reusable form controls, date formatting helpers, and voice dictation in `packages/shared`.
- **Problem:** (a) `SelectField` uses `value={defaultValue || field.state.value}`, visually locking any dropdown with a `defaultValue`; (b) `SubmitButton` spreads `{...props}` after `disabled={isSubmitting}`, so passing `disabled={!isDirty}` re-enables the button mid-submit; (c) `timeAgo(new Date(''))` throws an uncaught `RangeError` from `Intl.RelativeTimeFormat`, crashing any list rendering a bad timestamp; (d) `PromptBar` dictation closes over stale `draft` and has no `onerror` handler, overwriting typed text or sticking on "Listening…".
- **Fix:** Flip to `field.state.value || defaultValue` and use `useVisibleFieldErrors()` in `SelectField`/`ComboboxField`; compute `disabled={isSubmitting || disabled}`; guard `Number.isNaN(date.getTime())` in `timeAgo` and `elapsedPercent`; use a `draftRef` and `try/catch` + `onerror` in `PromptBar`.
- **If we skip it:** Shared UI bugs repeat across every form and list screen in `apps/web-ui`.
- **Status:** ✅ Fixed — (a) `field.state.value || defaultValue` and `useVisibleFieldErrors()` in Select/Combobox; (b) `disabled={isSubmitting || disabled}`; (c) `timeAgo`/`elapsedPercent` guard invalid dates; (d) dictation reads a `draftRef`, handles `onerror` and a throwing `start()`. Test: `packages/shared/src/lib/date.test.ts`.

### 18. [x] Marketing site leaks raw Markdown on `/changelog`, misformats promo dates, lacks a CSP, and copies local `.omc/` into static assets

- **Where:** `apps/main-web/lib/changelog.ts:L39-47`, `apps/main-web/app/pricing/tier-price.tsx:L8-14,L49-53`, `apps/main-web/next.config.ts:L3-17`, `apps/main-web/app/layout.tsx:L103-107`, `apps/main-web/public/.omc/`
- **What this is:** Public marketing site pages, security headers, and Cloudflare static asset output in `apps/main-web`.
- **Problem:** (a) `parseChangelog` anchors the commit link regex to `$`, so real entries with trailing `, references [#999](...)` (`CHANGELOG.md:372`) render raw Markdown and drop the link; (b) `TierPrice` renders `"until Invalid Date."` if `discountEndsAt` is empty and formats a WIB (`+07:00`) deadline in UTC; (c) `next.config.ts` sets no `Content-Security-Policy` while `layout.tsx` loads an external analytics script; (d) local untracked `apps/main-web/public/.omc/` gets copied into `.cloudflare/output/.../assets/.omc/`.
- **Fix:** Unanchor the commit regex and strip trailing issue refs; guard `discountEndsAt` and use `timeZone: 'Asia/Jakarta'`; add a tight CSP header in `next.config.ts`; delete `apps/main-web/public/.omc/` and ignore `.omc` in Cloudflare asset packaging.
- **If we skip it:** Visitors see broken changelog/pricing copy, and a manual deploy from a dev machine publishes local agent state files publicly.
- **Status:** ✅ Fixed — (a) commit regex accepts trailing issue refs; (b) promo date guarded and shown in `Asia/Jakarta`; (c) CSP header added in `next.config.ts`; (d) `public/.omc/` deleted and `public/.assetsignore` lists `.omc`. Test: `apps/main-web/lib/changelog.test.ts`.

### 19. [ ] Zero automated tests in `apps/web-ui`, `apps/main-web`, and `packages/shared`, plus untested billing checkout in `apps/api`

- **Where:** `apps/web-ui/package.json:L9-15`, `apps/main-web/package.json:L6-12`, `packages/shared/package.json:L27-29`, `apps/api/internal/handlers/billing.go:L82-268`, `apps/api/internal/lib/mcpclient/oauth.go:L34-157`, `apps/api/internal/lib/period/period.go:L8-13`
- **What this is:** Test coverage for the three TypeScript workspaces and the API's payment flows.
- **Problem:** All three JS/TS packages have zero `*.test.*` files and no `test` script—letting regressions like `parseChangelog`, `timeAgo`, `IPBlockList`, and `client-fetch.ts` ship unnoticed. In Go, `UpdatePlan`, `borderPayCheckout`, `WalletTopup`, `mcpclient.Discover`/`Fresh`, and `period.WeekStart` have zero tests.
- **Fix:** Add `bun test` scripts with focused unit tests for `client-fetch.ts`, `stream.ts`, `changelog.ts`, `date.ts`, and `select-field.tsx`, plus Go integration tests using `httptest.NewServer` as a fake BorderPay gateway.
- **If we skip it:** Every refactor in auth, billing, or shared components risks silent production regressions.
- **Status:** 🟡 **Partial.** Added `bun test` scripts (root + `web-ui`, `main-web`, `shared`) with tests for `client-fetch.ts`, `changelog.ts`, `date.ts`; Go integration suite now runs green (fixed three stale assertions it stopped on). Still open: `stream.ts`/`select-field.tsx` tests and Go billing tests with a fake BorderPay (`httptest.NewServer`).
