import AgentBotList from '@/components/block/agent-bot/agent-bot-list'
import { OrganizationGuard } from '@/components/block/settings/organization-guard'

export default function AgentBotsPage() {
  return (
    <OrganizationGuard emptyDescription="Create or switch to an organization to manage its agent bots.">
      {(organization) => <AgentBotList organizationId={organization.id} />}
    </OrganizationGuard>
  )
}
