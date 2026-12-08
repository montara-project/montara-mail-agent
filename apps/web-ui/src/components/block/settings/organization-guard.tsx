import type React from 'react'

import { Skeleton } from '@montara-mail/shared/ui/skeleton'

import type { Models } from '@/lib/api/models'

import NoOrganization, { OrganizationsError } from '@/components/block/settings/no-organization'
import { useActiveOrganization } from '@/hooks/use-active-organization'

/**
 * Guards organization-scoped settings pages with unified loading, error, and
 * empty-organization states so each route stays a thin wrapper.
 */
export function OrganizationGuard({
  emptyDescription,
  children,
}: {
  emptyDescription: string
  children: (organization: Models.Organization) => React.ReactNode
}) {
  const { organization, isPending, isError } = useActiveOrganization()

  if (isPending) return <Skeleton className="h-40" />
  if (isError) return <OrganizationsError />
  if (!organization) return <NoOrganization description={emptyDescription} />

  return <>{children(organization)}</>
}
