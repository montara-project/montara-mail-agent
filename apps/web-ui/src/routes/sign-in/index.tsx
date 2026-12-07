import { createFileRoute } from '@tanstack/react-router'

import SignInPage, { type SignInSearch } from '@/components/block/auth/sign-in-page'
import { redirectIfAuthenticated } from '@/lib/auth/handler'
import { nonEmptyString } from '@/lib/search-params'

export const Route = createFileRoute('/sign-in/')({
  validateSearch: (search: Record<string, unknown>): SignInSearch => ({
    via: nonEmptyString(search.via),
    // The query arrives as a string; compare loosely so ?totp=1 matches.
    totp: search.totp == 1 ? 1 : undefined,
    error: nonEmptyString(search.error),
  }),
  beforeLoad: () => redirectIfAuthenticated('/dashboard'),
  component: RouteComponent,
})

function RouteComponent() {
  const search = Route.useSearch()
  return <SignInPage {...search} />
}
