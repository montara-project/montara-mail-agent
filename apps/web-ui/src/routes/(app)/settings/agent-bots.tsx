import { createFileRoute } from '@tanstack/react-router'

import AgentBotsPage from '@/components/block/agent-bot/agent-bots-page'

export const Route = createFileRoute('/(app)/settings/agent-bots')({
  component: AgentBotsPage,
})
