import type { QueryClient } from '@tanstack/react-query'

import { Toaster } from '@montara-mail/shared/ui/sonner'
import { TanStackDevtools } from '@tanstack/react-devtools'
import { ReactQueryDevtoolsPanel } from '@tanstack/react-query-devtools'
import {
  createRootRouteWithContext,
  Outlet,
  useRouter,
  type ErrorComponentProps,
} from '@tanstack/react-router'
import { TanStackRouterDevtoolsPanel } from '@tanstack/react-router-devtools'

import ErrorPage from '@/components/block/common/error-page'
import NotFoundPage from '@/components/block/common/not-found-page'
import ThemeProvider from '@/lib/providers/themes'

/**
 * Root layout component that serves as the main wrapper for the application.
 *
 * Routing conventions:
 * - Use brackets for route grouping: (group)
 * - Prefix with `-` to ignore: -directory/ or -file.tsx
 * - File-based routing supported: e.g. students.add.tsx creates /students/add
 *
 * @see https://tanstack.com/router/latest/docs/framework/react/routing/routing-concepts
 */
const RootLayout = () => (
  <ThemeProvider>
    {/* outlet = react children */}
    <Outlet />
    {/* Top right, under the header: the bottom right holds the mail page's
    floating assistant, which toasts would cover. */}
    <Toaster position="top-right" offset={{ top: 72, right: 16 }} richColors closeButton />

    {/* declare devtools panel */}
    {import.meta.env.DEV && (
      <TanStackDevtools
        config={{
          // The mail page's floating assistant button holds the bottom right.
          position: 'bottom-left',
        }}
        plugins={[
          {
            name: 'Tanstack Router',
            render: <TanStackRouterDevtoolsPanel />,
          },
          {
            name: 'Tanstack Query',
            render: <ReactQueryDevtoolsPanel />,
          },
        ]}
      />
    )}
  </ThemeProvider>
)

export interface RouterContext {
  queryClient: QueryClient
}

export const Route = createRootRouteWithContext<RouterContext>()({
  component: RootLayout,
  notFoundComponent: NotFoundPage,
  errorComponent: RootError,
})

function RootError({ error }: ErrorComponentProps) {
  const router = useRouter()
  // invalidate() re-runs the loaders and resets the error boundary.
  return <ErrorPage error={error} onRetry={() => void router.invalidate()} />
}
