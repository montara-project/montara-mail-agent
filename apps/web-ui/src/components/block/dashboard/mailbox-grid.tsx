import { cn } from '@montara-mail/shared/lib/utils'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { Link, useNavigate } from '@tanstack/react-router'
import { Inbox, Plus, ShieldCheck } from 'lucide-react'
import React from 'react'

import { ProviderIcon } from '@/components/block/account/connector-list'
import QueryState from '@/components/block/common/query-state'
import SectionCard from '@/components/block/common/section-card'
import { ROW_LINK } from '@/components/block/dashboard/dashboard-helpers'
import { useMailAccounts, useSplitInbox } from '@/components/layout/mail/mail-panel'
import { SEARCH_KEYS } from '@/components/layout/mail/mail-search'
import { useHideEmails } from '@/hooks/use-hide-emails'

const SHORTCUTS = [
  { folder: 'inbox', label: 'Open unified inbox', icon: Inbox, digit: '1' },
  { folder: 'spam', label: 'Spam & blocked', icon: ShieldCheck, digit: '3' },
] as const

/** Connected mailboxes for the active organization. */
export function DashboardMailboxes() {
  const split = useSplitInbox()
  const { mask } = useHideEmails()
  const { data: accounts, isPending, isError, error, refetch } = useMailAccounts()

  return (
    <SectionCard
      title="Mailboxes"
      toolbar={
        accounts ? (
          <span className="text-ink-3 text-[0.75rem]">{accounts.length} connected</span>
        ) : null
      }
    >
      <QueryState
        isPending={isPending}
        isError={isError}
        error={error}
        onRetry={() => refetch()}
        isEmpty={!isPending && (accounts?.length ?? 0) === 0}
        loading={
          <div className="grid gap-3">
            {Array.from({ length: 3 }, (_, i) => (
              <div key={i} className="flex items-center gap-3">
                <Skeleton className="size-9 shrink-0 rounded-md" />
                <div className="grid flex-1 gap-1.5">
                  <Skeleton className="h-4 w-1/2" />
                  <Skeleton className="h-3 w-2/3" />
                </div>
              </div>
            ))}
          </div>
        }
        empty={
          <p className="text-muted-foreground py-6 text-center text-sm">
            No account is connected yet.{' '}
            <Link to="/account" className="text-foreground underline underline-offset-4">
              Connect one
            </Link>
          </p>
        }
      >
        <div className="-m-4 divide-y">
          {accounts?.map((account) => (
            <Link
              key={account.id}
              to="/mail"
              search={split ? { account: account.id } : {}}
              className={cn(ROW_LINK, 'flex items-center gap-2.5 px-4 py-[0.8125rem]')}
            >
              <span className="bg-muted grid size-7 shrink-0 place-items-center rounded-[0.5rem]">
                <ProviderIcon provider={account.provider} className="size-4" />
              </span>
              <span className="grid min-w-0 flex-1 gap-px">
                <span className="text-ink-strong truncate text-xs leading-4 font-semibold">
                  {mask(account.label)}
                </span>
                <span className="text-ink-3 truncate text-[0.71875rem] leading-[0.875rem]">
                  {mask(account.email)}
                </span>
              </span>
              <span
                className={cn(
                  'rounded-chip h-[1.125rem] min-w-5 shrink-0 px-1.5 text-center text-[0.71875rem] leading-[1.125rem] font-bold tabular-nums',
                  account.unread > 0 ? 'bg-secondary text-muted-foreground' : 'text-ink-3'
                )}
              >
                {account.unread}
              </span>
            </Link>
          ))}

          <Link
            to="/account"
            className={cn(ROW_LINK, 'flex items-center gap-2.5 px-4 py-[0.8125rem]')}
          >
            <span className="text-muted-foreground border-border grid size-7 shrink-0 place-items-center rounded-[0.5rem] border">
              <Plus className="size-3.5" aria-hidden />
            </span>
            <span className="grid min-w-0 flex-1 gap-px">
              <span className="text-ink-strong truncate text-xs leading-4 font-semibold">
                Connect a mailbox
              </span>
              <span className="text-ink-3 truncate text-[0.71875rem] leading-[0.875rem]">
                Gmail, Outlook, Yahoo, iCloud and IMAP
              </span>
            </span>
          </Link>
        </div>
      </QueryState>
    </SectionCard>
  )
}

/** Keyboard routes into the mailbox: ⌘ or Ctrl with the row's digit. */
export function DashboardShortcuts() {
  const navigate = useNavigate()

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (!event.metaKey && !event.ctrlKey) return
      const shortcut = SHORTCUTS.find((item) => item.digit === event.key)
      if (!shortcut) return
      event.preventDefault()
      void navigate({ to: '/mail', search: { folder: shortcut.folder } })
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [navigate])

  return (
    <SectionCard title="Shortcuts">
      <nav aria-label="Shortcuts" className="-m-4 grid">
        {SHORTCUTS.map((item) => (
          <Link
            key={item.folder}
            to="/mail"
            search={{ folder: item.folder }}
            className={cn(ROW_LINK, 'flex items-center gap-[0.6875rem] px-4 py-[0.78125rem]')}
          >
            <span className="bg-muted grid size-[1.625rem] shrink-0 place-items-center rounded-[0.4375rem]">
              <item.icon className="text-muted-foreground size-3.5" aria-hidden />
            </span>
            <span className="text-ink-strong flex-1 text-xs font-medium">{item.label}</span>
            <kbd className="text-ink-3 font-sans text-[0.71875rem] font-semibold">
              {SEARCH_KEYS.replace('K', item.digit)}
            </kbd>
          </Link>
        ))}
      </nav>
    </SectionCard>
  )
}
