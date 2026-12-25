import { activityLogQueries } from './activity-log'
import { agentQueries } from './agent'
import { agentBotQueries } from './agent-bot'
import { agentSkillQueries } from './agent-skill'
import { apiKeyQueries } from './api-key'
import { authQueries } from './auth'
import { billingQueries } from './billing'
import { emailAccountQueries } from './email-account'
import { ipBlockQueries } from './ip-block'
import { llmProviderQueries } from './llm-provider'
import { mailQueries } from './mail'
import { mcpServerQueries } from './mcp-server'
import { organizationQueries } from './organization'
import { passkeyQueries } from './passkey'
import { profileQueries } from './profile'
import { quotaQueries } from './quota'
import { resumeQueries } from './resume'

export const queries = {
  auth: authQueries,
  organizations: organizationQueries,
  emailAccounts: emailAccountQueries,
  mails: mailQueries,
  llmProvider: llmProviderQueries,
  profile: profileQueries,
  activityLog: activityLogQueries,
  agent: agentQueries,
  agentBots: agentBotQueries,
  agentSkills: agentSkillQueries,
  mcpServers: mcpServerQueries,
  apiKeys: apiKeyQueries,
  passkeys: passkeyQueries,
  ipBlocks: ipBlockQueries,
  billing: billingQueries,
  quota: quotaQueries,
  resumes: resumeQueries,
} as const
