import { createFileRoute } from '@tanstack/react-router'

import AccountPage, { type AccountSearch } from '@/components/block/account/account-page'
import { nonEmptyString } from '@/lib/search-params'

export const Route = createFileRoute('/(app)/account/')({
  validateSearch: (search: Record<string, unknown>): AccountSearch => ({
    oauth: nonEmptyString(search.oauth),
    code: nonEmptyString(search.code),
    state: nonEmptyString(search.state),
    error: nonEmptyString(search.error),
    view: nonEmptyString(search.view),
  }),
  component: RouteComponent,
})

function RouteComponent() {
  const search = Route.useSearch()
  return <AccountPage search={search} />
}
