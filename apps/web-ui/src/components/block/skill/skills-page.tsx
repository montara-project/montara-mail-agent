import { OrganizationGuard } from '@/components/block/settings/organization-guard'
import SkillList from '@/components/block/skill/skill-list'

export default function SkillsPage() {
  return (
    <OrganizationGuard emptyDescription="Create or switch to an organization to manage its skills.">
      {(organization) => <SkillList organizationId={organization.id} />}
    </OrganizationGuard>
  )
}
