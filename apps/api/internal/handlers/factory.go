package handlers

import (
	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/mailagent"
	"montara-mail-agent/api/internal/mailsync"
)

type Handlers struct {
	Health       *healthHandler
	Organization *organizationHandler
	EmailAccount *emailAccountHandler
	Mail         *mailHandler
	LLMProvider  *llmProviderHandler
	Profile      *profileHandler
	Passkey      *passkeyHandler
	ActivityLog  *activityLogHandler
	Agent        *agentHandler
	AgentBot     *agentBotHandler
	AgentSkill   *agentSkillHandler
	MCPServer    *mcpServerHandler
	APIKey       *apiKeyHandler
	MCP          *mcpEndpointHandler
	IPBlock      *ipBlockHandler
	Quota        *quotaHandler
	Billing      *billingHandler
	Resume       *resumeHandler
}

func New(app *app.Application) *Handlers {
	sync := mailsync.New(app)
	return &Handlers{
		Health:       &healthHandler{app: app},
		Organization: &organizationHandler{app: app},
		EmailAccount: &emailAccountHandler{app: app, sync: sync},
		Mail:         &mailHandler{app: app, sync: sync},
		LLMProvider:  &llmProviderHandler{app: app},
		Profile:      &profileHandler{app: app},
		Passkey:      &passkeyHandler{app: app},
		ActivityLog:  &activityLogHandler{app: app},
		Agent:        &agentHandler{app: app, sync: sync},
		AgentBot:     &agentBotHandler{app: app},
		AgentSkill:   &agentSkillHandler{app: app},
		MCPServer:    &mcpServerHandler{app: app},
		APIKey:       &apiKeyHandler{app: app},
		MCP:          &mcpEndpointHandler{mcp: mailagent.NewMCPHandler(app, sync)},
		IPBlock:      &ipBlockHandler{app: app},
		Quota:        &quotaHandler{app: app},
		Billing:      &billingHandler{app: app},
		Resume:       &resumeHandler{app: app},
	}
}
