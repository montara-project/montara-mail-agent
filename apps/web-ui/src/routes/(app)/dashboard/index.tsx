import { createFileRoute } from '@tanstack/react-router'

import DashboardPage from '@/components/block/dashboard/dashboard-page'

export const Route = createFileRoute('/(app)/dashboard/')({
  component: DashboardPage,
})
