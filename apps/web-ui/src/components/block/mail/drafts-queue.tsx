import { axiosErrorMessage } from '@montara-mail/shared/lib/axios-error'
import { Badge } from '@montara-mail/shared/ui/badge'
import { Button } from '@montara-mail/shared/ui/button'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Briefcase, Inbox } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'

import ComposeSheet from '@/components/block/mail/compose-sheet'
import JobApplicationDialog from '@/components/block/mail/job-application-dialog'
import NoOrganization from '@/components/block/settings/no-organization'
import { useMailAccounts } from '@/components/layout/mail/mail-panel'
import { useActiveAgentBot } from '@/hooks/use-active-agent-bot'
import { queries } from '@/lib/api/queries'

/** The queued drafts, or what stands in for them while there are none. */
function DraftRows({
  organizationId,
  onReview,
}: {
  organizationId: string
  onReview: (draft: Models.AgentDraft) => void
}) {
  const drafts = useQuery(queries.agent.drafts(organizationId, 'pending'))
  const { bots } = useActiveAgentBot()
  const approve = useMutation(queries.agent.approveDraft())
  const discard = useMutation(queries.agent.discardDraft())

  // Only the draft being decided waits; the rest of the queue stays usable.
  const deciding =
    (approve.isPending && approve.variables.id) || (discard.isPending && discard.variables)

  const decide = async (decision: 'approve' | 'discard', id: string) => {
    try {
      await (decision === 'approve' ? approve.mutateAsync({ id }) : discard.mutateAsync(id))
      toast.success(decision === 'approve' ? 'Draft sent' : 'Draft discarded')
    } catch (error) {
      toast.error(axiosErrorMessage(error))
    }
  }

  if (drafts.isPending) {
    return (
      <div className="grid gap-3 p-4">
        <Skeleton className="h-16" />
        <Skeleton className="h-16" />
      </div>
    )
  }
  const rows = drafts.data?.data ?? []
  if (rows.length === 0) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
        <Inbox className="text-muted-foreground size-6" aria-hidden />
        <p className="text-muted-foreground max-w-64 text-sm text-balance">
          No drafts waiting. The automation drafts replies for important mail here, and your job
          applications wait here too.
        </p>
      </div>
    )
  }
  return (
    <div className="flex-1 space-y-3 overflow-y-auto p-4">
      {rows.map((draft) => {
        const botName = bots.find((bot) => bot.id === draft.agent_bot_id)?.name
        const isApplication = !!draft.created_by
        return (
          <div key={draft.id} className="rounded-xl border p-3" aria-busy={deciding === draft.id}>
            <div className="flex items-center gap-2">
              <p className="min-w-0 flex-1 truncate text-sm font-medium" title={draft.subject}>
                {draft.subject || '(no subject)'}
              </p>
              {isApplication && (
                <Badge variant="info" appearance="light" className="shrink-0">
                  Job application
                </Badge>
              )}
              {botName && !isApplication && (
                <Badge variant="secondary" appearance="light" className="max-w-28 shrink-0">
                  <span className="truncate">{botName}</span>
                </Badge>
              )}
            </div>
            <p className="text-muted-foreground mt-0.5 truncate text-xs">
              To: {draft.to.join(', ')}
            </p>
            <p className="text-muted-foreground mt-1 line-clamp-3 whitespace-pre-line text-xs">
              {draft.text}
            </p>
            <div className="mt-3 flex gap-2">
              {isApplication ? (
                <Button
                  size="sm"
                  className="h-7"
                  disabled={deciding === draft.id}
                  onClick={() => onReview(draft)}
                >
                  Review
                </Button>
              ) : (
                <Button
                  size="sm"
                  className="h-7"
                  disabled={deciding === draft.id}
                  onClick={() => void decide('approve', draft.id)}
                >
                  Approve &amp; send
                </Button>
              )}
              <Button
                size="sm"
                variant="ghost"
                className="h-7"
                disabled={deciding === draft.id}
                onClick={() => void decide('discard', draft.id)}
              >
                Discard
              </Button>
            </div>
          </div>
        )
      })}
    </div>
  )
}

/**
 * The review queue: replies the automation drafted, and the job applications
 * the user asked for here. An application is always opened before it is sent.
 */
export default function DraftsQueue({
  organizationId,
  emailAccountId,
}: {
  organizationId?: string
  /** The mailbox open in Mail, which a new application is sent from by default. */
  emailAccountId?: string
}) {
  const { data: accounts } = useMailAccounts()
  const [applying, setApplying] = React.useState(false)
  // The draft as it was opened: a refetch behind the editor must not reload it.
  const [reviewing, setReviewing] = React.useState<Models.AgentDraft | null>(null)

  if (!organizationId) {
    return (
      <NoOrganization description="Create or switch to an organization to review its drafts." />
    )
  }
  return (
    <>
      <div className="shrink-0 border-b px-4 py-2">
        <Button
          size="sm"
          variant="outline"
          className="w-full"
          disabled={!accounts?.length}
          onClick={() => setApplying(true)}
        >
          <Briefcase aria-hidden />
          New job application
        </Button>
      </div>
      <DraftRows organizationId={organizationId} onReview={setReviewing} />
      {applying && !!accounts?.length && (
        <JobApplicationDialog
          accounts={accounts}
          defaultAccountId={emailAccountId}
          onClose={() => setApplying(false)}
        />
      )}
      {reviewing && (
        <ComposeSheet
          key={reviewing.id}
          open
          onOpenChange={(open) => !open && setReviewing(null)}
          accounts={accounts}
          review={reviewing}
        />
      )}
    </>
  )
}
