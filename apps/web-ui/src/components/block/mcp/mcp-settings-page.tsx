import { axiosErrorMessage } from '@montara-mail/shared/lib/axios-error'
import { useMutation } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import React from 'react'
import { toast } from 'sonner'

import MCPServerList from '@/components/block/mcp/mcp-server-list'
import { OrganizationGuard } from '@/components/block/settings/organization-guard'
import { queries } from '@/lib/api/queries'

export type MCPSearch = {
  code?: string
  state?: string
  error?: string
}

function MCPOAuthOutcome({ search }: { search: MCPSearch }) {
  const { code, state, error } = search
  const navigate = useNavigate()
  const finish = useMutation(queries.mcpServers.oauthFinish())
  // React runs the effect twice in development; a code is good for one exchange.
  const started = React.useRef(false)

  React.useEffect(() => {
    const hasCallback = Boolean(code && state)
    if (started.current || (!error && !hasCallback)) return
    started.current = true
    void navigate({ to: '/settings/mcp', search: {}, replace: true })

    if (error || !code || !state) {
      toast.error(error ?? 'The sign-in came back incomplete')
      return
    }

    finish.mutate(
      { code, state },
      {
        onSuccess: ({ name }) => toast.success(`${name} connected; its tools are synced`),
        onError: (err) => toast.error(axiosErrorMessage(err)),
      }
    )
  }, [code, state, error, navigate, finish])

  return null
}

export default function MCPSettingsPage({ search }: { search: MCPSearch }) {
  return (
    <OrganizationGuard emptyDescription="Create or switch to an organization to manage its MCP servers.">
      {(organization) => (
        <>
          <MCPOAuthOutcome search={search} />
          <MCPServerList organizationId={organization.id} />
        </>
      )}
    </OrganizationGuard>
  )
}
