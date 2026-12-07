import { toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { Button } from '@montara-mail/shared/ui/button'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ChevronRight, Loader2, ShieldX } from 'lucide-react'

import QueryState from '@/components/block/common/query-state'
import SectionCard from '@/components/block/common/section-card'
import { HEAD_LINK, useOrgScope } from '@/components/block/dashboard/dashboard-helpers'
import { senderName } from '@/components/layout/mail/mail-data'
import { useHideEmails } from '@/hooks/use-hide-emails'
import { queries } from '@/lib/api/queries'

const QUARANTINE_LIMIT = 3

function RestoreButton({ mailId, sender }: { mailId: string; sender: string }) {
  const move = useMutation(queries.mails.move(mailId))
  return (
    <Button
      variant="outline"
      size="xs"
      aria-label={`Restore mail from ${sender}`}
      className="border-border text-ink-strong rounded-chip h-5 shrink-0 bg-transparent px-2 text-[0.71875rem] font-semibold shadow-none pointer-coarse:h-9"
      disabled={move.isPending}
      onClick={() => move.mutate('inbox', { onError: toastAxiosError })}
    >
      {move.isPending && <Loader2 className="size-3 animate-spin" aria-hidden />}
      Restore
    </Button>
  )
}

/** Mail held in spam with a quick Restore action. */
export function QuarantinedMail() {
  const scope = useOrgScope()
  const { mask } = useHideEmails()
  const { data, isPending, isError, error, refetch } = useQuery(
    queries.mails.list(scope, { folder: 'spam', offset: 0, limit: QUARANTINE_LIMIT })
  )
  const mails = data?.data ?? []
  const total = data?.metadata.total ?? 0

  return (
    <SectionCard
      title="Quarantined"
      badge={
        total > 0 && (
          <span className="bg-warning/12 text-warning-ink rounded-tag px-1.5 py-0.5 text-[0.71875rem] leading-[0.875rem] font-bold tabular-nums">
            {total}
          </span>
        )
      }
      toolbar={
        <Link to="/mail" search={{ folder: 'spam' }} className={HEAD_LINK}>
          Review all
          <ChevronRight />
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
            {Array.from({ length: 3 }, (_, i) => (
              <div key={i} className="flex items-center gap-3">
                <Skeleton className="size-9 shrink-0 rounded-md" />
                <div className="grid flex-1 gap-1.5">
                  <Skeleton className="h-4 w-1/2" />
                  <Skeleton className="h-3 w-3/4" />
                </div>
              </div>
            ))}
          </div>
        }
        empty={
          <p className="text-muted-foreground py-6 text-center text-sm">
            Nothing is quarantined. Suspicious mail will show up here.
          </p>
        }
      >
        <div className="-m-4">
          {mails.map((mail) => {
            const sender = mask(mail.from_email || senderName(mail))
            return (
              <div
                key={mail.id}
                className="hover:bg-accent/50 flex items-center gap-[0.6875rem] px-4 py-[0.5625rem]"
              >
                <span className="bg-warning/8 text-warning flex size-[1.625rem] shrink-0 items-center justify-center rounded-[0.4375rem]">
                  <ShieldX className="size-[0.8125rem]" aria-hidden />
                </span>
                <div className="grid min-w-0 flex-1 gap-px">
                  <span className="text-ink-strong truncate text-xs leading-4 font-semibold">
                    {sender}
                  </span>
                  <span className="text-ink-3 truncate text-[0.78125rem] leading-4">
                    {mail.subject || '(no subject)'}
                  </span>
                </div>
                <RestoreButton mailId={mail.id} sender={sender} />
              </div>
            )
          })}
        </div>
      </QueryState>
    </SectionCard>
  )
}
