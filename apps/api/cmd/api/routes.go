package main

import (
	fiberadapter "github.com/Authula/authula/adapters/fiber"
	"github.com/gofiber/fiber/v3"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/config"
	"montara-mail-agent/api/internal/handlers"
	"montara-mail-agent/api/internal/middlewares"
)

// Per-IP request budgets per minute: tight on the auth routes and on model
// calls and mailbox syncs, loose on the rest of the API.
const (
	authRateLimit = 30
	apiRateLimit  = 120
	aiRateLimit   = 10
)

func routes(r *fiber.App, app *app.Application) {
	h := handlers.New(app)
	m := middlewares.New(app)

	r.Get("/", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"name":    app.Config.App.Name,
			"edition": config.Edition,
		})
	})
	r.Get("/health", h.Health.Check)
	exempt := clientExempt(app)

	// Email and password sign-in is enabled by default; it is blocked here
	// only when OIDC_DISABLE_PASSWORD_LOGIN is set while OIDC is configured.
	// Blocked here rather than by disabling the plugin, which the super-user
	// seeder still needs.
	if !app.Config.PasswordLogin() {
		r.Use(authBasePath+"/email-password", func(fiber.Ctx) error { return fiber.ErrNotFound })
	}

	// Authula: email & password, Google OAuth2, OIDC and magic-link sign-in,
	// plus GET /me and POST /sign-out, all under authBasePath. The limiter
	// guards password guessing and sign-in/reset email flooding.
	r.Use(authBasePath,
		middlewares.RateLimit(authRateLimit, exempt),
		fiberadapter.New(fiberadapter.Config{Handler: app.Auth.Handler()}),
	)

	// BorderPay pushes payment states here without a session; the shared
	// webhook token authenticates it. Registered before the /v1 group, whose
	// limiter mounts on the shared prefix: a 429 must not cost a paid top-up.
	if !config.Community() {
		r.Post("/v1/webhooks/borderpay", h.Quota.BorderPayWebhook)
	}

	// ponytail: the limiters count in memory, so each replica has its own
	// budget; give them shared storage once there is more than one instance.
	v1 := r.Group("/v1", middlewares.RateLimit(apiRateLimit, exempt))

	// Which OAuth buttons the web app shows; public, the sign-in page needs it.
	v1.Get("/oauth-providers", h.Health.OAuthProviders)

	// Every route below needs a signed-in user; what they may touch follows
	// from their organizations (see handlers.member). Idempotency comes last,
	// after the caller is known, and replays a repeated write instead of
	// applying it twice (see middlewares.Idempotency). One guard serves every
	// write route: its keys are already scoped per route, and a shared cache
	// means a single in-memory store instead of one per route.
	idempotent := middlewares.Idempotency()

	// Model calls and IMAP syncs are slow and may be paid, so they share a
	// tighter budget.
	slow := middlewares.RateLimit(aiRateLimit, exempt)

	// The signed-in user's own account. Password checks share the slow
	// budget, which also slows guessing the current password.
	me := v1.Group("/me", m.Authorization)
	me.Get("/security", h.Profile.Security)
	me.Get("/activity-logs", h.ActivityLog.ListMine)
	me.Patch("/", idempotent, h.Profile.Update)
	me.Patch("/preferences", idempotent, h.Profile.UpdatePreferences)
	// The CVs that job applications are written from. An upload is converted
	// by the markitdown container, so it shares the slow budget.
	me.Get("/resumes", h.Resume.List)
	me.Post("/resumes", slow, idempotent, h.Resume.Create)
	me.Get("/resumes/:id", h.Resume.Get)
	me.Put("/resumes/:id", idempotent, h.Resume.Update)
	me.Delete("/resumes/:id", idempotent, h.Resume.Delete)
	me.Get("/resumes/:id/file", h.Resume.File)
	me.Put("/password", slow, idempotent, h.Profile.ChangePassword)
	// Where the user is signed in; revoking one ends its session and tokens.
	me.Get("/sessions", h.Profile.Sessions)
	me.Delete("/sessions", idempotent, h.Profile.RevokeOtherSessions)
	me.Delete("/sessions/:id", idempotent, h.Profile.RevokeSession)
	// Passkeys: options, then the browser's answer. Not idempotent: a replay
	// would answer with a challenge already used. The options check the
	// password, so they share the slow budget against guessing it.
	me.Get("/passkeys", h.Passkey.List)
	me.Post("/passkeys/options", slow, h.Passkey.Options)
	me.Post("/passkeys", h.Passkey.Create)
	me.Delete("/passkeys/:id", idempotent, h.Passkey.Delete)
	// Deleting the account deletes everything it owns, so it shares the slow
	// budget with the same reasoning as the password check.
	me.Delete("/", slow, idempotent, h.Profile.DeleteAccount)
	// The keys MCP clients sign in to /mcp with.
	me.Get("/api-keys", h.APIKey.List)
	// The Community Edition has no plans, quota or purchases: the routes don't exist.
	if !config.Community() {
		// Token quota and the pay-as-you-go top-ups.
		me.Get("/quota", h.Quota.Status)
		me.Get("/quota/topups", h.Quota.ListTopups)
		me.Get("/quota/topups/:id", h.Quota.GetTopup)
		// Each purchase below calls BorderPay, so they share the slow budget.
		me.Post("/quota/topups", slow, idempotent, h.Quota.CreateTopup)
		// Pricing plans, the subscription that renews from the IDR wallet, and
		// the wallet's ledger and top-ups.
		me.Get("/billing/plans", h.Billing.Plans)
		me.Put("/billing/plans/:code", idempotent, h.Billing.UpdatePlan)
		me.Get("/billing/subscription", h.Billing.Subscription)
		me.Post("/billing/subscription/checkout", slow, idempotent, h.Billing.Checkout)
		me.Post("/billing/subscription/auto-renew", idempotent, h.Billing.AutoRenew)
		me.Get("/billing/wallet", h.Billing.Wallet)
		me.Get("/billing/wallet/topups", h.Billing.WalletTopups)
		me.Get("/billing/wallet/topups/:id", h.Billing.WalletTopupByID)
		me.Post("/billing/wallet/topup", slow, idempotent, h.Billing.WalletTopup)
	}
	// Not idempotent: a replay would serve the key itself from the cache. A
	// duplicate key is cheap to revoke.
	me.Post("/api-keys", h.APIKey.Create)
	me.Delete("/api-keys/:id", idempotent, h.APIKey.Delete)

	organizations := v1.Group("/organizations", m.Authorization)
	organizations.Get("/", h.Organization.List)
	organizations.Get("/:id", h.Organization.Get)
	organizations.Post("/", idempotent, h.Organization.Create)
	organizations.Put("/:id", idempotent, h.Organization.Update)
	organizations.Delete("/:id", idempotent, h.Organization.Delete)
	organizations.Put("/:id/prune", idempotent, h.Organization.SetPrune)
	organizations.Put("/:id/restore", idempotent, h.Organization.Restore)
	organizations.Delete("/:id/force", idempotent, h.Organization.DeletePermanently)
	organizations.Get("/:id/stats", h.Organization.Stats)
	organizations.Get("/:id/activity-logs", h.ActivityLog.ListByOrganization)
	organizations.Get("/:id/email-accounts", h.EmailAccount.List)
	organizations.Post("/:id/email-accounts", slow, idempotent, h.EmailAccount.Create)
	organizations.Post("/:id/email-accounts/oauth/:provider", h.EmailAccount.OAuthStart)
	organizations.Get("/:id/mails", h.EmailAccount.OrganizationMails)
	organizations.Get("/:id/llm-provider", h.LLMProvider.Get)
	organizations.Put("/:id/llm-provider", idempotent, h.LLMProvider.Put)
	organizations.Delete("/:id/llm-provider", idempotent, h.LLMProvider.Delete)
	organizations.Post("/:id/llm-provider/models", slow, h.LLMProvider.Models)

	// Every provider the user can see, the platform one (super user only to
	// change) and moving a provider between organizations and the platform.
	llmProviders := v1.Group("/llm-providers", m.Authorization)
	llmProviders.Get("/", h.LLMProvider.List)
	llmProviders.Put("/platform", idempotent, h.LLMProvider.Put)
	llmProviders.Delete("/platform", idempotent, h.LLMProvider.Delete)
	llmProviders.Post("/platform/models", slow, h.LLMProvider.Models)
	llmProviders.Put("/:id/scope", idempotent, h.LLMProvider.SetScope)
	organizations.Get("/:id/mcp-servers", h.MCPServer.List)
	organizations.Post("/:id/mcp-servers", slow, idempotent, h.MCPServer.Create)
	organizations.Post("/:id/mcp-servers/test", slow, h.MCPServer.TestDraft)
	organizations.Get("/:id/agent-bots", h.AgentBot.List)
	organizations.Post("/:id/agent-bots", idempotent, h.AgentBot.Create)
	organizations.Get("/:id/skills", h.AgentSkill.List)
	organizations.Post("/:id/skills", idempotent, h.AgentSkill.Create)
	organizations.Put("/:id/skills/builtin/:key", idempotent, h.AgentSkill.SetBuiltin)

	// The OAuth consent flow's return address: a browser navigation from the
	// provider, so no signed-in caller and no API envelope — the handler
	// redirects to the web app either way. Registered before the
	// email-accounts group below: that group's authorization middleware
	// mounts on the shared prefix and would otherwise run for it too.
	v1.Get("/email-accounts/oauth/:provider/callback", h.EmailAccount.OAuthCallback)
	emailAccounts := v1.Group("/email-accounts", m.Authorization)
	// The web app finishes an OAuth connection here, signed in as whoever
	// started it (see OAuthCallback).
	emailAccounts.Post("/oauth/:provider/finish", slow, h.EmailAccount.OAuthFinish)
	emailAccounts.Get("/:id/mails", h.EmailAccount.Mails)
	emailAccounts.Delete("/:id", idempotent, h.EmailAccount.Delete)
	emailAccounts.Post("/:id/transfer", idempotent, h.EmailAccount.Transfer)
	emailAccounts.Put("/:id/prune", idempotent, h.EmailAccount.SetPrune)
	emailAccounts.Post("/:id/prune", slow, idempotent, h.EmailAccount.Prune)
	emailAccounts.Post("/:id/sync", slow, h.EmailAccount.Sync)
	emailAccounts.Post("/:id/send", slow, idempotent, h.EmailAccount.Send)
	emailAccounts.Post("/:id/application-drafts", slow, idempotent, h.EmailAccount.DraftApplication)

	mails := v1.Group("/mails", m.Authorization)
	mails.Post("/bulk", slow, idempotent, h.Mail.Bulk)
	mails.Get("/:id", h.Mail.Get)
	mails.Patch("/:id", idempotent, h.Mail.Patch)
	// Each of these talks to the mail server, so they share the slow budget.
	mails.Delete("/:id", slow, idempotent, h.Mail.Delete)
	mails.Post("/:id/move", slow, idempotent, h.Mail.Move)
	mails.Post("/:id/forward", slow, idempotent, h.Mail.Forward)
	mails.Post("/:id/reply", slow, idempotent, h.Mail.Reply)
	mails.Post("/:id/summary", slow, h.Mail.Summary)
	mails.Post("/:id/reply-suggestions", slow, h.Mail.ReplySuggestions)
	mails.Post("/:id/draft-reply", slow, h.Mail.DraftReply)
	mails.Post("/:id/skills/:key", slow, h.Mail.RunSkill)

	// A hosted MCP server's sign-in returns here: a browser navigation, so
	// registered before the authorized group below, like the mail callback.
	v1.Get("/mcp-servers/oauth/callback", h.MCPServer.OAuthCallback)

	// Contacting a server (sync, test, sign-in) shares the slow budget: each
	// one reaches out to a host the user typed.
	mcpServers := v1.Group("/mcp-servers", m.Authorization)
	mcpServers.Post("/oauth/finish", slow, h.MCPServer.OAuthFinish)
	mcpServers.Put("/:id", slow, idempotent, h.MCPServer.Update)
	mcpServers.Delete("/:id", idempotent, h.MCPServer.Delete)
	mcpServers.Post("/:id/sync", slow, h.MCPServer.Sync)
	mcpServers.Post("/:id/test", slow, h.MCPServer.Test)
	mcpServers.Post("/:id/oauth/start", slow, h.MCPServer.OAuthStart)

	// MCP clients outside the app: the agent's mailbox tools, signed in with
	// an API key only (see middlewares.APIKey). Every method goes to the MCP
	// handler, which answers the ones a stateless server has no use for.
	r.All(handlers.MCPPath, middlewares.RateLimit(apiRateLimit, exempt), m.APIKey, h.MCP.Serve)

	// The addresses the whole server refuses; super user only (see
	// ipblock.Guard, which enforces them before any route).
	ipBlocks := v1.Group("/ip-blocks", m.Authorization)
	ipBlocks.Get("/", h.IPBlock.List)
	ipBlocks.Post("/", idempotent, h.IPBlock.Create)
	ipBlocks.Delete("/:id", idempotent, h.IPBlock.Delete)

	// Agent bots are organization settings, so the flat group lets the web app
	// edit one by its own id without repeating the organization.
	agentBots := v1.Group("/agent-bots", m.Authorization)
	agentBots.Get("/:id", h.AgentBot.Get)
	agentBots.Put("/:id", idempotent, h.AgentBot.Update)
	agentBots.Delete("/:id", idempotent, h.AgentBot.Delete)

	// Custom skills, by their own id like the agent bots.
	skills := v1.Group("/skills", m.Authorization)
	skills.Put("/:id", idempotent, h.AgentSkill.Update)
	skills.Delete("/:id", idempotent, h.AgentSkill.Delete)

	// The drafts queue. It calls no model, so it stays out of the agent's AI
	// budget: registered first, these routes answer before that limiter runs.
	// Only sending is slow.
	drafts := v1.Group("/agent/drafts", m.Authorization)
	drafts.Get("/", h.Agent.Drafts)
	drafts.Put("/:id", h.Agent.UpdateDraft)
	drafts.Post("/:id/approve", slow, h.Agent.ApproveDraft)
	drafts.Post("/:id/discard", h.Agent.DiscardDraft)

	// The mail agent: a copilot over one mailbox, its conversation history,
	// and the approvals its proposals wait for. The chat streams its answer
	// over SSE, and one turn can run several model calls, so it shares the
	// AI budget rather than the general one.
	agent := v1.Group("/agent", m.Authorization, middlewares.RateLimit(aiRateLimit, exempt))
	agent.Get("/conversations", h.Agent.Conversations)
	agent.Post("/conversations", h.Agent.CreateConversation)
	agent.Get("/conversations/:id", h.Agent.Conversation)
	agent.Delete("/conversations/:id", h.Agent.DeleteConversation)
	agent.Post("/chat", h.Agent.Chat)
	agent.Post("/actions/:id/approve", h.Agent.ApproveAction)
	agent.Post("/actions/:id/deny", h.Agent.DenyAction)
}
