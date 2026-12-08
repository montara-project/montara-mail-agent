> Part of [CODE_ISSUES.md](../CODE_ISSUES.md).

## Must fix

### 1. [x] Uppercase JSON keys bypass every API validator and crash handlers

- **Where:** `apps/api/internal/lib/request_validator.go:L50-74,L137-155`, `apps/api/internal/handlers/api_key.go:L141`, `apps/api/internal/handlers/llm_provider.go:L108`, `apps/api/internal/handlers/mcp_server.go:L397`, `apps/api/internal/handlers/mail.go:L466`
- **What this is:** Every API write runs through `ValidateRequestBody` or `ValidateJSON` to check input rules before decoding into a Go struct.
- **Problem:** The validator checks exact lowercase keys in a map, then Go's JSON decoder binds struct fields case-insensitively. Sending `{"Organization_Id":"not-a-uuid"}` skips validation and panics at `uuid.MustParse` (same in `llm_provider.go:108`, `mcp_server.go:397`, `mail.go:466`); sending `{"Expires_In_Days":99999}` mints a 273-year API key; sending `{"Image":"javascript:alert(1)"}` stores a script URL as an avatar.
- **Fix:** Reject any JSON key where `strings.ToLower(k) != k` before validating in both `ValidateRequestBody` and `ValidateJSON`, and replace `uuid.MustParse` with `uuid.Parse` in those four handlers.
- **If we skip it:** Any signed-in user can bypass every input rule on the API or crash handlers on demand.
- **Status:** ✅ Fixed — JSON keys are lowercased (recursively) before the rules run, so they validate exactly what `encoding/json` binds; two keys folding to the same name are refused with 400 (`foldKeys` in `ValidateRequestBody`/`ValidateJSON`). The four `uuid.MustParse` calls are `uuid.Parse` with a 400. Tests: `TestValidateRequestBodyFoldsKeyCase`, `TestValidateRequestBodyRejectsMalformedInput`.

### 2. [x] A stolen access token can read the 2FA secret or turn 2FA off

- **Where:** `apps/api/cmd/api/authula.go:L100-109,L597-624`
- **What this is:** Auth hooks guard two-factor authentication (TOTP) endpoints so a stolen 15-minute access token alone cannot take over an account.
- **Problem:** Only `POST /v1/auth/totp/enable` checks `ConfirmIdentity` (password or fresh sign-in). `GET /totp/get-uri`, `POST /totp/disable`, and `POST /totp/generate-backup-codes` accept any valid bearer token with no re-confirmation.
- **Fix:** Match `POST /totp/disable` and `POST /totp/generate-backup-codes` in the same `ConfirmIdentity` hook, and remove `GET /totp/get-uri` from `authRouteMappings` (or gate it the same way).
- **If we skip it:** Anyone who steals a short-lived access token can export the user's TOTP secret or permanently disable 2FA.
- **Status:** ✅ Fixed — `ConfirmIdentity` hook now also guards `POST /totp/disable` and `POST /totp/generate-backup-codes`; `GET /totp/get-uri` is unmapped and answered 404 by a before-hook. Web UI asks for the password before turning 2FA off or making new backup codes.

### 3. [x] OIDC sign-in can delete a real user or leave an attacker's password active

- **Where:** `apps/api/cmd/api/authula.go:L395,L647-677`, `apps/api/cmd/api/oidc.go:L116-180`
- **What this is:** `oidcGate` blocks new accounts when `OIDC_AUTO_PROVISION=false` and enforces verified email addresses on OIDC (OpenID Connect) logins.
- **Problem:** Two bugs: (a) `createdUsers` tracks every user created in the last 60 seconds across all sign-up methods, so an existing user created under a minute ago who signs in with OIDC while `OIDC_AUTO_PROVISION=false` gets permanently deleted by `users.Purge`; (b) OIDC is skipped by `claimVerifiedEmail`, so if someone pre-registered a victim's email with an attacker password, linking OIDC either locks the victim out forever or leaves the attacker's password working.
- **Fix:** Track newly created users only inside the OIDC callback request, and run `claimVerifiedEmail` when OIDC links a verified identity onto an unverified account.
- **If we skip it:** Real accounts can be wiped on login, and pre-registered accounts stay open to password hijacking.
- **Status:** ✅ Fixed — (a) `createdUsers.take` only counts a creation made after the OIDC callback started (`markOIDCStart` before-hook); (b) `oidcGate` runs `claimVerifiedEmail` for an email-linked unverified user (drops the planted password). Tests: `TestOIDCGate`, `TestCreatedUsers`.

### 4. [x] Auto-drafter writes every reply without seeing the email body

- **Where:** `apps/api/internal/mailagent/automation.go:L101-164`, `apps/api/internal/repositories/mail.go:L56-60`
- **What this is:** The background auto-drafter reads important unread emails and asks the AI to draft replies.
- **Problem:** `importantMail` fetches emails through `Mail.List`, which uses `scanMailTeaser` and explicitly sets `m.Body = ""`. `draftReply` never loads the full email, so `<email>` always sends an empty body to the AI; `testAgentDrafts` missed this because its fake LLM ignores the prompt.
- **Fix:** Call `Mail.Get(ctx, m.ID)` for each eligible mail in `importantMail` (at most 5 per run), and assert in `testAgentDrafts` that the prompt includes the body.
- **If we skip it:** Every auto-drafted reply in production is written blind from only the sender and subject line.
- **Status:** ✅ Fixed — `importantMail` loads each eligible mail with `Mail.Get`; `testAgentDrafts` asserts the prompt carries the body.

### 5. [x] Agent email forwards drop the approved note and block note-less forwards

- **Where:** `apps/api/internal/mailagent/tools.go:L143-154,L384-415`, `apps/api/internal/handlers/agent.go:L414-462`
- **What this is:** The AI agent can propose forwarding an email, and the user clicks Approve to send it.
- **Problem:** `proposeForward` passes `note` into `t.propose`, which rejects an empty string (even though the tool schema marks `note` optional) and saves it under JSON key `"text"`. On approval, `executeAction` reads `payload.Note` (`"note"`), which is always empty.
- **Fix:** For `AgentActionFwd` in `tools.go`, allow an empty note and store it under `"note"`, and read `cmp.Or(payload.Note, payload.Text)` in `handlers/agent.go` for existing pending rows.
- **If we skip it:** Users cannot forward without a note, and every note they approve is silently lost.
- **Status:** ✅ Fixed — Forwards store the note under `"note"` and may be empty; approval reads `cmp.Or(payload.Note, payload.Text)`; the agent panel shows the note.

### 6. [x] Incremental mail sync skips messages forever when over 200 arrive at once

- **Where:** `apps/api/internal/mailsync/mailsync.go:L255-287,L319-336`
- **What this is:** `newUIDs` caps how many new emails a single sync run downloads from IMAP.
- **Problem:** When more than 200 emails arrive between syncs (busy mailbox, bulk move, or recovery after a short outage), `newUIDs` takes the _last_ 200 UIDs (`uids[len(uids)-limit:]`). `MaxUID` then jumps to the highest UID, so the skipped older messages are never fetched again.
- **Fix:** Slice from the end only on the first sync (`initial == true`); on incremental syncs, take the oldest 200 (`uids[:limit]`) so the cursor catches up without gaps.
- **If we skip it:** Busy mailboxes permanently miss emails with no error shown to the user.
- **Status:** ✅ Fixed — Incremental syncs keep the oldest `perRunLimit` UIDs; first sync still keeps the newest. Test: `TestNewUIDs`.

### 7. [x] Command-based MCP servers are killed right after their first tool call

- **Where:** `apps/api/internal/mailagent/mcp.go:L89-106`, `apps/api/internal/mcptools/mcptools.go:L85-91`, `apps/api/internal/lib/mcpclient/mcpclient.go:L86-89`
- **What this is:** During an agent turn, `callMCP` starts a local command MCP server once and caches its session for later tool calls in the same turn.
- **Problem:** `callMCP` creates a per-call timeout context with `defer cancel()` and passes it to `mcptools.Connect`, which binds the child process lifetime to that context (`exec.CommandContext`). When the first tool call returns, `defer cancel()` kills the subprocess while keeping the dead session cached, so the second tool call always fails.
- **Fix:** Pass the turn-scoped parent `ctx` to `mcptools.Connect`, use the 60-second child context only for `mcpclient.CallTool`, and drop dead sessions from the cache on error.
- **If we skip it:** Any multi-step agent turn using a command MCP server breaks on step two.
- **Status:** ✅ Fixed — MCP sessions live on the turn's context; the 60s timeout bounds the handshake and each `CallTool` separately; a failed call closes and drops the cached session.

### 8. [x] A dropped chat stream permanently breaks that conversation

- **Where:** `apps/api/internal/mailagent/agent.go:L139-169,L219-269`
- **What this is:** The agent saves the AI's tool calls to the database, runs each tool, and streams progress over SSE (Server-Sent Events) to the browser.
- **Problem:** If the user closes the tab or loses network mid-loop, `emit` returns an error and the loop exits before saving results for the remaining tools. On every later turn, the API sends unmatched `tool_calls` to Anthropic/OpenAI, which rejects the request with HTTP 400 forever.
- **Fix:** Always save results (or an interrupted placeholder) for every tool call in the step even if `emit` fails, and guard `chatHistory` to fill any missing tool result.
- **If we skip it:** One network blip during a slow tool call permanently bricks that chat thread.
- **Status:** ✅ Fixed — A failed emit/persist stores an interrupted result for every remaining call (with `context.WithoutCancel`); `chatHistory` fills any unanswered call (`answerAllCalls`). Test: `TestChatHistoryAnswersInterruptedCalls`.

### 9. [x] Mail sync and auto-drafting stall other tenants and double-charge AI tokens across replicas

- **Where:** `apps/api/internal/mailsync/mailsync.go:L378-406`, `apps/api/internal/mailagent/automation.go:L64-150`, `apps/api/migrations/0010_create_agent_tables.up.sql:L240-260`
- **What this is:** Background loops sync every mailbox every 5 minutes and queue auto-drafts. (`mailsync.go:379` notes this in a `ponytail:` comment, but the assumed multi-tenant Cloud SaaS load already crosses its limit.)
- **Problem:** Sync runs one mailbox at a time with a 2-minute timeout, so 3 stuck accounts delay every other customer past the 5-minute window. With 2+ replicas, every replica syncs and drafts the same mailboxes at once, doubling AI token charges and creating duplicate drafts because `agent_drafts` has no unique index on `mail_id`.
- **Fix:** Sync with a small worker pool (e.g. 8–16 workers), claim each account/org with a Postgres advisory lock (`pg_try_advisory_lock`), add a unique index on `agent_drafts (mail_id) WHERE mail_id IS NOT NULL`, and add a per-call timeout in `AutoDraftOnce`.
- **If we skip it:** Mail delivery falls behind for all customers, and multi-replica deploys bill users twice and queue duplicate drafts.
- **Status:** ✅ Fixed — Sync runs up to 8 workers (at most a third of the DB pool, so lock-holding workers can't starve it), each account behind `pg_try_advisory_lock` (`repositories.TryLock`); the auto-drafter locks per org and bounds each model call to 1 minute; migration `0022_sync_indexes` adds unique `agent_drafts (mail_id) WHERE mail_id IS NOT NULL` (older duplicates released first).

### 10. [x] Concurrent subscription checkouts return 500 and failed checkouts lock the user out for 2 hours

- **Where:** `apps/api/internal/handlers/billing.go:L177-208`, `apps/api/internal/repositories/billing.go:L114-120,L371-378`
- **What this is:** Starts a paid plan checkout via BorderPay and cleans up the pending row if BorderPay fails.
- **Problem:** Two simultaneous checkout clicks hit the unique DB constraint `uq_subscriptions_one_live`, and `SubscriptionRepository.Create` does not translate unique violations into `409 Conflict`, returning a `500`. If BorderPay fails on a cancelled request, `ExpirePending` runs with the cancelled `c.Context()`, fails cleanup, and leaves a broken pending row blocking retries for 2 hours.
- **Fix:** Wrap the error with `translateUnique` in `SubscriptionRepository.Create`, and expire that exact `sub.ID` using `context.WithoutCancel(c.Context())` with a 5-second timeout.
- **If we skip it:** Paying users see 500 errors or get locked out of subscribing for two hours after a brief gateway timeout.
- **Status:** ✅ Fixed — `SubscriptionRepository.Create` translates the unique violation to 409; a failed gateway call expires that exact checkout (`ExpireCheckout`) on `context.WithoutCancel` + 5s.

### 11. [x] Logging out during a token refresh can log the user back in, and chat drops sessions on temporary errors

- **Where:** `apps/web-ui/src/lib/api/client-fetch.ts:L38-115`, `apps/web-ui/src/lib/auth/email-auth.ts:L75-85`, `apps/web-ui/src/lib/api/agent/stream.ts:L27-38`
- **What this is:** Browser code that refreshes expired 15-minute access tokens for API requests and Agent Chat streams.
- **Problem:** If a user clicks Log out while a background poll's token refresh is in flight, the refresh finishes after `clearAuthTokens()` and writes fresh cookies back; `/v1/auth/sign-out` itself is also missing from the 401 exclusion list. Separately, `stream.ts` catches _any_ refresh error (including a temporary 502 or network drop) and immediately wipes cookies and kicks the user to `/sign-in`.
- **Fix:** Add an `authEpoch` counter incremented on `clearAuthTokens()` so stale refreshes never write cookies, exclude `/v1/auth/sign-out` from 401 retry, and clear tokens in `stream.ts` only on an actual `401` response.
- **If we skip it:** Users can stay logged in after clicking Log out on a shared machine, or lose unsaved drafts on a momentary network blip.
- **Status:** ✅ Fixed — `authEpoch` bumps on `clearAuthTokens`, so a refresh finishing after sign-out drops its tokens; `/v1/auth/sign-out` excluded from 401 retry; `stream.ts` signs out only on a 401 refresh. Test: `apps/web-ui/src/lib/api/client-fetch.test.ts`.

### 12. [x] Unchecked `?oauth=` URL parameter lets a link fire a POST to any API path

- **Where:** `apps/web-ui/src/components/block/account/account-page.tsx:L22-51`, `apps/web-ui/src/lib/api/services/email-account.ts:L19`
- **What this is:** Finishes connecting an OAuth mailbox when the user returns to `/account?oauth=...&code=...&state=...`.
- **Problem:** Raw `search.oauth` is pasted directly into `` `${path}/oauth/${provider}/finish` `` with no allowlist check or URL encoding. A crafted link like `/account?oauth=../../me/something%3F&code=1&state=1` triggers an authenticated POST with the user's Bearer token to another API path.
- **Fix:** Check `oauth` against the fixed list of supported mailbox OAuth providers before mutating, and wrap `provider` in `encodeURIComponent`.
- **If we skip it:** A malicious link sent to a signed-in user can trigger unintended authenticated POST requests.
- **Status:** ✅ Fixed — `?oauth=` must be one of `gmail|outlook|yahoo|zoho` before finishing; provider path segments are `encodeURIComponent`-ed.
