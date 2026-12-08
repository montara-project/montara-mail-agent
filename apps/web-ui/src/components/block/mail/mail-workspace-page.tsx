import { toastProgress } from '@montara-mail/shared/lib/axios-error'
import { cn } from '@montara-mail/shared/lib/utils'
import { Button } from '@montara-mail/shared/ui/button'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { MailOpen, Sparkles } from 'lucide-react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import React from 'react'

import MailList, { useMailPage } from '@/components/block/mail/mail-list'
import MailReader from '@/components/block/mail/mail-reader'
import {
  isEditableOrModalOpen,
  type MailSearch,
  nextMailByKey,
} from '@/components/block/mail/mail-workspace-helpers'
import {
  useAgentPanelPosition,
  useMailAccount,
  useMailAccounts,
  useSplitInbox,
} from '@/components/layout/mail/mail-panel'
import { SEARCH_KEYS } from '@/components/layout/mail/mail-search'
import { useActiveOrganization } from '@/hooks/use-active-organization'
import { queries } from '@/lib/api/queries'

const AgentPanel = React.lazy(() => import('@/components/block/mail/agent-panel'))
const AGENT_PANE = 'hidden w-80 shrink-0 lg:flex xl:w-96'
const AGENT_FLOAT =
  'fixed right-7 bottom-7 z-50 hidden h-[min(38rem,calc(100svh-7rem))] w-96 max-w-[calc(100vw-3.5rem)] overflow-hidden rounded-xl border bg-card shadow-lg lg:block'
const SEND_KEYS =
  typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘↵' : 'Ctrl+↵'

function EmptyReaderPane() {
  return (
    <div className="bg-background text-foreground relative hidden flex-1 md:block">
      <div className="absolute inset-0 flex flex-col items-center justify-center gap-2.5 px-6 text-center">
        <span className="grid size-13 place-items-center rounded-lg border bg-muted" aria-hidden>
          <MailOpen className="size-5.5 text-ink-3" />
        </span>
        <p className="text-sm font-semibold">Select a message</p>
        <p className="text-ink-3 text-[0.78125rem]">
          Pick a message to read it here, or start with {SEARCH_KEYS} to search.
        </p>
      </div>
      <div className="absolute bottom-6 start-6 flex flex-col gap-1.5">
        <div className="flex items-center gap-2.5">
          <kbd className="grid h-5 w-11 place-items-center rounded-chip bg-muted font-mono text-[0.71875rem] font-semibold text-muted-foreground">
            J / K
          </kbd>
          <span className="text-ink-3 text-[0.71875rem]">Next or previous message</span>
        </div>
        <div className="flex items-center gap-2.5">
          <kbd className="grid h-5 w-11 place-items-center rounded-chip bg-muted font-mono text-[0.71875rem] font-semibold text-muted-foreground">
            E
          </kbd>
          <span className="text-ink-3 text-[0.71875rem]">Archive</span>
        </div>
        <div className="flex items-center gap-2.5">
          <kbd className="grid h-5 w-11 place-items-center rounded-chip bg-muted font-mono text-[0.71875rem] font-semibold text-muted-foreground">
            {SEND_KEYS}
          </kbd>
          <span className="text-ink-3 text-[0.71875rem]">Send draft</span>
        </div>
      </div>
    </div>
  )
}

export default function MailWorkspacePage({ search }: { search: MailSearch }) {
  const { mail: mailId, agent, about } = search
  const account = useMailAccount()
  const split = useSplitInbox()
  const position = useAgentPanelPosition()
  const { data: accounts } = useMailAccounts()
  const aboutMail = useQuery(queries.mails.get(about))
  const aboutAccountId = aboutMail.data?.email_account_id
  const { organization } = useActiveOrganization()

  const [lastAboutAccountId, setLastAboutAccountId] = React.useState<string>()
  if (aboutAccountId && aboutAccountId !== lastAboutAccountId) {
    setLastAboutAccountId(aboutAccountId)
  }
  const unattachedAccountId =
    accounts?.find((item) => item.id === lastAboutAccountId)?.id ?? accounts?.[0]?.id
  const globalAccountId = about && !aboutMail.isError ? aboutAccountId : unattachedAccountId
  const agentAccountId = split === false ? globalAccountId : account?.id

  const navigate = useNavigate()
  const floatingButton = React.useRef<HTMLButtonElement>(null)
  const closeAgent = async () => {
    await navigate({ to: '/mail', search: (s) => ({ ...s, agent: undefined }) })
    floatingButton.current?.focus()
  }

  const floating = position === 'floating'
  const reduceMotion = useReducedMotion()
  const floatTransition = {
    duration: reduceMotion ? 0 : 0.25,
    ease: [0.2, 0, 0, 1] as const,
  }

  const { data: page } = useMailPage()
  const mails = page?.data ?? []
  const bulk = useMutation(queries.mails.bulk())
  const [focusMailId, setFocusMailId] = React.useState<string>()

  const moveArchive = React.useEffectEvent(async (id: string) => {
    const index = mails.findIndex((item) => item.id === id)
    const neighbour = index === -1 ? undefined : (mails[index + 1] ?? mails[index - 1])
    const progress = toastProgress('Archiving 1 mail...')
    try {
      const res = await bulk.mutateAsync({ action: 'move', folder: 'archive', ids: [id] })
      progress.success(res.message ?? 'Done')
      await navigate({
        to: '/mail',
        search: (prev) => (prev.mail === id ? { ...prev, mail: neighbour?.id } : prev),
      })
    } catch (error) {
      progress.error(error)
    }
  })

  const onKey = React.useEffectEvent(async (event: KeyboardEvent) => {
    if (event.metaKey || event.ctrlKey || event.altKey || event.repeat) return
    const key = event.key.toLowerCase()
    if (key !== 'j' && key !== 'k' && key !== 'e') return
    if (isEditableOrModalOpen(event.target as HTMLElement | null)) return

    if (key === 'e') {
      if (mailId && !bulk.isPending) {
        event.preventDefault()
        void moveArchive(mailId)
      }
      return
    }

    const next = nextMailByKey(mails, mailId, key)
    if (!next) return
    event.preventDefault()
    setFocusMailId(next.id)
    await navigate({ to: '/mail', search: (prev) => ({ ...prev, mail: next.id }) })
  })

  React.useEffect(() => {
    const handler = (event: KeyboardEvent) => onKey(event)
    window.addEventListener('keydown', handler)
    return () => window.removeEventListener('keydown', handler)
  }, [])

  const paneClass = floating ? 'h-full w-full' : AGENT_PANE
  const panel = agent ? (
    <React.Suspense fallback={<div className={paneClass} />}>
      <AgentPanel
        key={agentAccountId}
        emailAccountId={agentAccountId}
        organizationId={organization?.id}
        onClose={floating ? closeAgent : undefined}
        className={paneClass}
      />
    </React.Suspense>
  ) : null

  return (
    <>
      <div className="bg-border flex h-[calc(100svh-5.5rem)] gap-px overflow-hidden rounded-xl border bg-clip-padding">
        <MailList
          className={cn('w-full md:w-80 lg:w-96 bg-background', mailId && 'hidden md:flex')}
        />
        {mailId ? (
          <MailReader key={mailId} mailId={mailId} focusSubject={focusMailId === mailId} />
        ) : (
          <EmptyReaderPane />
        )}
        {!floating && panel}
      </div>
      {floating && (
        <>
          <motion.div
            className="fixed right-7 bottom-7 z-40 hidden lg:block"
            initial={false}
            animate={agent ? { opacity: 0, scale: 0.6 } : { opacity: 1, scale: 1 }}
            transition={floatTransition}
            inert={agent}
          >
            <Button
              ref={floatingButton}
              className="size-14 rounded-full shadow-lg"
              aria-label="Open AI assistant"
              title="AI assistant"
              onClick={() => navigate({ to: '/mail', search: (s) => ({ ...s, agent: true }) })}
            >
              <Sparkles className="size-5" />
            </Button>
          </motion.div>
          <AnimatePresence initial={false}>
            {panel && (
              <motion.div
                key="agent"
                className={AGENT_FLOAT}
                style={{ transformOrigin: 'bottom right' }}
                initial={{ opacity: 0, scale: 0.6 }}
                animate={{ opacity: 1, scale: 1 }}
                exit={{ opacity: 0, scale: 0.6 }}
                transition={floatTransition}
              >
                {panel}
              </motion.div>
            )}
          </AnimatePresence>
        </>
      )}
    </>
  )
}
