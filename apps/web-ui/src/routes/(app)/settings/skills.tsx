import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { createFileRoute } from '@tanstack/react-router'

import NoOrganization, { OrganizationsError } from '@/components/block/settings/no-organization'
import SkillList from '@/components/block/skill/skill-list'
import { useActiveOrganization } from '@/hooks/use-active-organization'

export const Route = createFileRoute('/(app)/settings/skills')({
  component: RouteComponent,
})

function RouteComponent() {
  const { organization, isPending, isError } = useActiveOrganization()

  if (isPending) return <Skeleton className="h-40" />
  if (isError) {
    return <OrganizationsError />
  }
  if (!organization) {
    return (
      <NoOrganization description="Create or switch to an organization to manage its skills." />
    )
  }
  return <SkillList organizationId={organization.id} />
}
