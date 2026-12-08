import { shortDay } from '@montara-mail/shared/lib/date'
import { cn } from '@montara-mail/shared/lib/utils'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'

import type { Models } from '@/lib/api/models'

import QueryState from '@/components/block/common/query-state'
import SectionCard from '@/components/block/common/section-card'
import {
  avatarColor,
  HEAD_LINK,
  ROW_LINK,
  useOrgScope,
} from '@/components/block/dashboard/dashboard-helpers'
import { senderName } from '@/components/layout/mail/mail-data'
import { useHideEmails } from '@/hooks/use-hide-emails'
import { queries } from '@/lib/api/queries'

const RECENT_LIMIT = 6

function MessageRow({ mail }: { mail: Models.Mail }) {
  const { mask } = useHideEmails()
  const name = senderName(mail)
  const color = avatarColor(mail.from_email || name)

  return (
    <Link
      to="/mail"
      search={{ mail: mail.id }}
      className={cn(
        ROW_LINK,
        'flex items-center gap-3 px-4 py-[0.6875rem]',
        !mail.is_read && 'bg-muted'
      )}
    >
      <span
        className="flex size-[2.125rem] shrink-0 items-center justify-center rounded-full border text-[0.84375rem] font-bold uppercase"
        style={{
          backgroundColor: `${color}1f`,
          borderColor: `${color}33`,
          color,
        }}
      >
        {name.charAt(0).toUpperCase()}
      </span>
      <span className="grid min-w-0 flex-1 grid-cols-[minmax(0,1fr)] gap-0.5">
        <span className="flex items-baseline gap-[0.4375rem] text-[0.84375rem] leading-[1.0625rem]">
          <span
            className={cn(
              'max-w-[60%] shrink-0 truncate',
              mail.is_read ? 'text-ink-strong font-semibold' : 'font-bold'
            )}
          >
            {mask(name)}
          </span>
          {mail.subject && (
            <span
              className={cn(
                'min-w-0 truncate',
                mail.is_read ? 'text-muted-foreground font-medium' : 'text-ink-strong font-semibold'
              )}
            >
              · {mail.subject}
            </span>
          )}
        </span>
        {mail.teaser && (
          <span className="text-ink-3 truncate text-[0.78125rem] leading-4">{mail.teaser}</span>
        )}
      </span>
      <span className="flex shrink-0 items-center gap-[0.5625rem]">
        <span
          className={cn(
            'min-w-13 text-end text-[0.75rem] font-medium tabular-nums',
            mail.is_read ? 'text-ink-3' : 'text-muted-foreground'
          )}
        >
          {shortDay(new Date(mail.received_at))}
        </span>
        <span
          aria-hidden
          className={cn('size-1.5 rounded-full', !mail.is_read && 'bg-foreground')}
        />
        {!mail.is_read && <span className="sr-only">Unread</span>}
      </span>
    </Link>
  )
}

/** The inbox's latest mail, across the organization's accounts. */
export function RecentMessages() {
  const scope = useOrgScope()
  const { data, isPending, isError, error, refetch } = useQuery(
    queries.mails.list(scope, { folder: 'inbox', offset: 0, limit: RECENT_LIMIT })
  )
  const mails = data?.data ?? []
  const unread = data?.metadata.unread ?? 0

  return (
    <SectionCard
      title="Recent messages"
      badge={
        unread > 0 && (
          <span className="bg-secondary text-muted-foreground rounded-tag px-[0.4375rem] py-0.5 text-[0.71875rem] leading-[0.875rem] font-semibold tabular-nums">
            {unread} new
          </span>
        )
      }
      toolbar={
        <Link to="/mail" className={HEAD_LINK}>
          View all
          <ArrowRight />
        </Link>
      }
    >
      <QueryState
        isPending={isPending && !!scope}
        isError={isError}
        error={error}
        onRetry={() => refetch()}
        isEmpty={mails.length === 0}
        loading={
          <div className="grid gap-3">
            {Array.from({ length: 4 }, (_, i) => (
              <div key={i} className="flex items-center gap-3">
                <Skeleton className="size-9 shrink-0 rounded-full" />
                <div className="grid flex-1 gap-1.5">
                  <Skeleton className="h-4 w-2/3" />
                  <Skeleton className="h-3 w-full" />
                </div>
              </div>
            ))}
          </div>
        }
        empty={
          <p className="text-muted-foreground py-6 text-center text-sm">
            No mail in the inbox yet.
          </p>
        }
      >
        <div className="-m-4 divide-y">
          {mails.map((mail) => (
            <MessageRow key={mail.id} mail={mail} />
          ))}
        </div>
      </QueryState>
    </SectionCard>
  )
}
