import { createFileRoute } from '@tanstack/react-router'

import { parseMailSearch } from '@/components/block/mail/mail-workspace-helpers'
import MailWorkspacePage from '@/components/block/mail/mail-workspace-page'

/** Folders live in the sidebar panel (see AppSidebar); this route renders the mail workspace. */
export const Route = createFileRoute('/(app)/mail/')({
  validateSearch: parseMailSearch,
  component: RouteComponent,
})

function RouteComponent() {
  const search = Route.useSearch()
  return <MailWorkspacePage search={search} />
}
