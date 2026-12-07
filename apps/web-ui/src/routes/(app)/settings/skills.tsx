import { createFileRoute } from '@tanstack/react-router'

import SkillsPage from '@/components/block/skill/skills-page'

export const Route = createFileRoute('/(app)/settings/skills')({
  component: SkillsPage,
})
