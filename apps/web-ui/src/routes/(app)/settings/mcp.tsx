import { createFileRoute } from '@tanstack/react-router'

import MCPSettingsPage, { type MCPSearch } from '@/components/block/mcp/mcp-settings-page'
import { nonEmptyString } from '@/lib/search-params'

export const Route = createFileRoute('/(app)/settings/mcp')({
  validateSearch: (search: Record<string, unknown>): MCPSearch => ({
    code: nonEmptyString(search.code),
    state: nonEmptyString(search.state),
    error: nonEmptyString(search.error),
  }),
  component: RouteComponent,
})

function RouteComponent() {
  const search = Route.useSearch()
  return <MCPSettingsPage search={search} />
}
