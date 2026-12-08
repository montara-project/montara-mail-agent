import type { PromptCommand } from '@montara-mail/shared/ui/prompt-bar'
import type { ThinkingRow } from '@montara-mail/shared/ui/thinking-state'

import { axiosErrorMessage } from '@montara-mail/shared/lib/axios-error'
import { cn } from '@montara-mail/shared/lib/utils'
import { Badge } from '@montara-mail/shared/ui/badge'
import { Button } from '@montara-mail/shared/ui/button'
import PromptBar from '@montara-mail/shared/ui/prompt-bar'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import StreamingText from '@montara-mail/shared/ui/streaming-text'
import ThinkingState from '@montara-mail/shared/ui/thinking-state'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate, useSearch } from '@tanstack/react-router'
import {
  AlignLeft,
  FileText,
  Inbox,
  Link2,
  Mail,
  PenLine,
  Plus,
  Search,
  Sparkles,
  X,
} from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import type { AgentStreamEvent } from '@/lib/api/agent/stream'
import type { Models } from '@/lib/api/models'

import Hint from '@/components/block/common/hint'
import Markdown from '@/components/block/common/markdown'
import { useEnabledSkills } from '@/components/block/mail/skill-menu'
import NoOrganization from '@/components/block/settings/no-organization'
import { useMailAccounts } from '@/components/layout/mail/mail-panel'
import { useActiveAgentBot } from '@/hooks/use-active-agent-bot'
import { useHideEmails } from '@/hooks/use-hide-emails'
import { streamAgentChat } from '@/lib/api/agent/stream'
import { queries } from '@/lib/api/queries'
import { getQueryClient } from '@/lib/providers/react-query'

/** The kinds of proposal the agent waits for approval on, in the UI's words. */
const ACTION_LABELS: Record<Models.AgentActionKind, string> = {
  send_reply: 'Reply',
  send_email: 'New email',
  forward: 'Forward',
}

/** A settled proposal's state, in the UI's words; pending shows its buttons instead. */
const STATUS_LABELS: Record<Models.AgentActionStatus, string> = {
  pending: 'Waiting',
  approved: 'Approved',
  denied: 'Denied',
  done: 'Sent',
  failed: 'Failed',
}

/** The badge color of each status: green once sent, red when it failed. */
const STATUS_VARIANTS: Record<
  Models.AgentActionStatus,
  React.ComponentProps<typeof Badge>['variant']
> = {
  pending: 'secondary',
  approved: 'secondary',
  denied: 'secondary',
  done: 'success',
  failed: 'destructive',
}

const TABS = [
  ['chat', 'Chat'],
  ['drafts', 'AI Drafts'],
] as const

/** Starting points for an empty chat; a click fills the composer, it does not send. */
const STARTERS: { label: string; icon: typeof Search }[] = [
  { label: 'Find an email', icon: Search },
  { label: 'Summarize a thread', icon: AlignLeft },
  { label: 'Draft a reply', icon: PenLine },
]
/** The same, once an email is attached. */
const EMAIL_STARTERS: { label: string; icon: typeof Search }[] = [
  { label: 'Summarize this email', icon: FileText },
  { label: 'Draft a reply to it', icon: PenLine },
  { label: 'List what it asks of me', icon: AlignLeft },
]

/** The composer's / menu: each fills in a prompt to finish and send. The skills join it. */
const QUICK_PROMPTS: PromptCommand[] = [
  {
    key: 'find',
    name: '/find',
    desc: 'Find an email',
    prompt: 'Find the emails about ',
  },
  {
    key: 'unread',
    name: '/unread',
    desc: 'What needs me today',
    prompt: 'What unread mail needs my attention today?',
  },
]
/** The same, once an email is attached. */
const EMAIL_QUICK_PROMPTS: PromptCommand[] = [
  {
    key: 'asks',
    name: '/asks',
    desc: 'What it asks of me',
    prompt: 'List what this email asks of me',
  },
  {
    key: 'sender',
    name: '/sender',
    desc: 'Earlier mail from the sender',
    prompt: 'Find my earlier emails with this sender',
  },
]

/** A skill's /command: its built-in key, or its name in lower-case-with-dashes. */
const skillCommand = (skill: Models.AgentSkill) =>
  '/' +
  (skill.builtin ? skill.key : skill.name.toLowerCase())
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')

/**
 * "search_mails" → "Search mails", and an MCP server's "mcp__exa__web_search"
 * → "exa · web_search": tool names as the chat shows them.
 */
const toolLabel = (name?: string) => {
  if (!name) return 'Tool'
  const [, server, tool] = name.match(/^mcp__(.+?)__(.+)$/) ?? []
  if (server && tool) return `${server} · ${tool}`
  return name.replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase())
}

interface AgentPanelProps {
  /** The mailbox the conversation is bound to. */
  emailAccountId?: string
  /** The organization whose draft queue the automation fills. */
  organizationId?: string
  /** Closes the panel; floating mode passes it, the embedded pane doesn't. */
  onClose?: () => void
  className?: string
}

/** One streamed step the chat shows between prompt and answer. */
type LiveRow = {
  kind: 'tool' | 'action'
  name?: string
  text?: string
  payload?: unknown
}

/** The history as the chat shows it: messages, and each run of tool calls as one trace. */
type Block =
  | { kind: 'message'; message: Models.AgentMessage }
  | { kind: 'tools'; id: string; rows: ThinkingRow[] }

function toBlocks(messages: Models.AgentMessage[]): Block[] {
  const blocks: Block[] = []
  for (const message of messages) {
    if (message.role === 'tool') {
      const row = { primary: toolLabel(message.tool_name) }
      const last = blocks.at(-1)
      if (last?.kind === 'tools') last.rows.push(row)
      else blocks.push({ kind: 'tools', id: message.id, rows: [row] })
      continue
    }
    // An empty assistant turn only called tools; the trace stands for it.
    if (message.role === 'assistant' && !message.content) continue
    blocks.push({ kind: 'message', message })
  }
  return blocks
}

const toolsDone = (n: number) => `Used ${n} ${n === 1 ? 'tool' : 'tools'}`

/** The composer's hint: why it is locked, or what to ask. */
function promptPlaceholder(emailAccountId?: string, about?: string, mailbox?: string) {
  if (!emailAccountId) return 'Select a mailbox first'
  if (about) return 'Ask about this email…'
  return mailbox ? `Ask about ${mailbox}…` : 'Ask the assistant…'
}

/**
 * The mail copilot: a chat bound to the active mailbox, with the agent's tool
 * progress shown as it works and its proposed outbound mail awaiting an
 * explicit approval. Desktop only — the mail layout's third pane.
 */
export default function AgentPanel({
  emailAccountId,
  organizationId,
  onClose,
  className,
}: AgentPanelProps) {
  const [tab, setTab] = React.useState<'chat' | 'drafts'>('chat')
  const { data: accounts } = useMailAccounts()
  const mailbox = accounts?.find((item) => item.id === emailAccountId)
  const { mask } = useHideEmails()
  const [conversationId, setConversationId] = React.useState<string>()
  const [input, setInput] = React.useState('')
  const [streaming, setStreaming] = React.useState(false)
  const [live, setLive] = React.useState<LiveRow[]>([])
  // What the agent says it is doing, shown on the thinking trace.
  const [status, setStatus] = React.useState<string>()
  // This turn's answer: the history row that holds it reveals once.
  const [freshText, setFreshText] = React.useState<string>()
  // The current turn's failure, kept until the next send (failed turns
  // persist nothing server-side to show).
  const [turnError, setTurnError] = React.useState<string>()
  const abort = React.useRef<AbortController | null>(null)
  const scrollRef = React.useRef<HTMLDivElement>(null)
  const inputRef = React.useRef<HTMLTextAreaElement>(null)
  // The email attached from the reader's "Ask AI" button; it rides along with
  // every question until it is removed.
  const { about } = useSearch({ strict: false })
  const navigate = useNavigate()
  const aboutMail = useQuery(queries.mails.get(about)).data
  const detach = () => navigate({ to: '/mail', search: (s) => ({ ...s, about: undefined }) })
  // The id the running turn writes into: state would be stale in the stream's
  // closures, since the conversation event may set it mid-stream.
  const conversationIdRef = React.useRef<string | undefined>(undefined)
  // The persona each turn speaks as; picked in the header, shared with the
  // reply composer's suggestions.
  const { personas, activeBot, activeBotId, setActiveBotId } = useActiveAgentBot()
  // Enabled skills are / commands too: picking one fills in its command, and
  // a message that starts with it runs as that skill.
  const skills = useEnabledSkills()
  const skillCommands: PromptCommand[] = skills.map((skill) => ({
    key: `skill:${skill.key}`,
    name: skillCommand(skill),
    desc: skill.description || skill.name,
    prompt: `${skillCommand(skill)} `,
  }))

  const detail = useQuery(queries.agent.conversation(conversationId))
  const messages = detail.data?.data.messages ?? []
  const actions = detail.data?.data.actions ?? []
  // Shares the queue's cache entry, so the count and the Drafts tab stay in step.
  const pendingDrafts = useQuery(queries.agent.drafts(organizationId, 'pending')).data?.data.length

  // Attaching an email is a prompt to ask about it: back to the chat, with
  // the composer focused once it has mounted.
  const [seenAbout, setSeenAbout] = React.useState(about)
  if (about !== seenAbout) {
    setSeenAbout(about)
    if (about) setTab('chat')
  }
  React.useEffect(() => {
    if (about) inputRef.current?.focus()
  }, [about])

  // Keep the newest message in view while the turn streams.
  React.useEffect(() => {
    scrollRef.current?.scrollTo({ top: scrollRef.current.scrollHeight })
  }, [messages.length, live.length, streaming])

  const startNewChat = () => {
    if (streaming) return
    conversationIdRef.current = undefined
    setConversationId(undefined)
    setLive([])
    setStatus(undefined)
    setFreshText(undefined)
    setTurnError(undefined)
    setInput('')
  }

  const send = async () => {
    const typed = input.trim()
    if (!typed || streaming || !emailAccountId) return
    const [command] = typed.split(/\s+/)
    const skill = skills.find((s) => skillCommand(s) === command.toLowerCase())
    // The server needs words to keep as the user's message; a bare command names the skill.
    const message = skill
      ? typed.slice(command.length).trim() || `Run the ${skill.name} skill`
      : typed

    setInput('')
    setLive([])
    setStatus(undefined)
    setFreshText(undefined)
    setTurnError(undefined)
    setStreaming(true)
    abort.current = new AbortController()

    const onEvent = (event: AgentStreamEvent) => {
      switch (event.type) {
        case 'conversation': {
          const payload = event.payload as { id: string } | undefined
          if (payload?.id) {
            conversationIdRef.current = payload.id
            setConversationId(payload.id)
          }
          break
        }
        case 'status':
          setStatus(event.text)
          break
        case 'tool':
          setLive((prev) => [...prev, { kind: 'tool', name: event.name, text: event.text }])
          break
        case 'action':
          setLive((prev) => [...prev, { kind: 'action', payload: event.payload }])
          break
        case 'message':
          // The answer is shown from the refetched history, revealed there.
          setFreshText(event.text)
          break
        case 'error': {
          // A failed turn persists nothing server-side, so the error lives
          // here until the next send — not in the transient stream rows.
          const message = event.text ?? 'The turn failed'
          setTurnError(message)
          toast.error(message)
          break
        }
      }
    }

    try {
      await streamAgentChat(
        {
          conversation_id: conversationId,
          email_account_id: emailAccountId,
          mail_id: about,
          agent_bot_id: activeBot?.id,
          skill: skill?.key,
          message,
        },
        onEvent,
        abort.current.signal
      )
    } catch (error) {
      if ((error as Error).name !== 'AbortError') {
        setTurnError(axiosErrorMessage(error))
        toast.error(axiosErrorMessage(error))
      }
    } finally {
      abort.current = null
      // The turn's rows are in the database; refetch the conversation the
      // stream wrote into, then drop the transient copies. The trace keeps
      // working until then, so the answer lands without a gap.
      if (conversationIdRef.current) {
        await getQueryClient().invalidateQueries({ queryKey: ['agent'] })
      }
      setLive([])
      setStatus(undefined)
      setStreaming(false)
    }
  }

  const stop = () => abort.current?.abort()
  // Another mailbox remounts the panel: a turn still running here must not go on unseen.
  React.useEffect(() => () => abort.current?.abort(), [])

  const ask = (prompt: string) => {
    setInput(prompt)
    inputRef.current?.focus()
  }

  const empty = !conversationId && live.length === 0 && !streaming
  const blocks = toBlocks(messages)
  const lastMessage = blocks.filter((block) => block.kind === 'message').at(-1)
  const liveTools = live.filter((row) => row.kind === 'tool')

  return (
    <div className={cn('flex min-w-0 flex-col', className)} data-agent-panel>
      {/* Header: the same 3.5rem as the list and reader toolbars, so the borders line up. */}
      <div className="flex h-14 shrink-0 items-center gap-2.5 border-b px-3">
        <span className="grid size-[1.625rem] shrink-0 place-items-center rounded-[0.4375rem] border border-accent-ink/25 bg-accent-tint">
          <Sparkles className="size-3.5 text-accent-soft" aria-hidden />
        </span>
        <div className="grid min-w-0 flex-1 leading-tight">
          <h2 className="text-[0.84375rem] font-bold">Assistant</h2>
          <p className="text-ink-3 flex items-center gap-1 font-mono text-[0.6875rem] font-semibold">
            <span className="size-1 rounded-full bg-success" aria-hidden />
            {activeBot?.name ?? 'Assistant'} · ready
          </p>
        </div>
        <Hint label="New chat">
          <Button
            variant="ghost"
            size="icon"
            className="bg-muted hover:bg-accent size-6 rounded-md shadow-none [&_svg]:size-3"
            aria-label="New chat"
            disabled={streaming || (empty && !turnError)}
            onClick={startNewChat}
          >
            <Plus />
          </Button>
        </Hint>
        {onClose && (
          <Hint label="Close">
            <Button
              variant="ghost"
              size="icon"
              className="bg-muted hover:bg-accent size-6 rounded-md shadow-none [&_svg]:size-3"
              aria-label="Close AI assistant"
              onClick={onClose}
            >
              <X />
            </Button>
          </Hint>
        )}
      </div>

      {/* Tabs */}
      <div className="shrink-0 border-b px-4 py-2">
        <div role="tablist" aria-label="Assistant" className="bg-muted flex rounded-lg p-0.5">
          {TABS.map(([id, label]) => (
            <button
              key={id}
              id={`agent-tab-${id}`}
              type="button"
              role="tab"
              aria-selected={tab === id}
              aria-controls={`agent-panel-${id}`}
              tabIndex={tab === id ? 0 : -1}
              onClick={() => setTab(id)}
              onKeyDown={(e) => {
                if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
                const other = id === 'chat' ? 'drafts' : 'chat'
                setTab(other)
                document.getElementById(`agent-tab-${other}`)?.focus()
              }}
              className={cn(
                'focus-visible:ring-ring/50 flex flex-1 items-center justify-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium transition-colors outline-none focus-visible:ring-[0.1875rem]',
                tab === id
                  ? 'bg-background dark:bg-input shadow-sm'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {label}
              {id === 'drafts' && !!pendingDrafts && (
                <span className="rounded-full bg-accent-ink/15 px-1.5 text-[0.75rem] text-accent-ink tabular-nums">
                  {pendingDrafts}
                </span>
              )}
            </button>
          ))}
        </div>
      </div>

      {tab === 'drafts' ? (
        <div
          id="agent-panel-drafts"
          role="tabpanel"
          aria-labelledby="agent-tab-drafts"
          className="flex min-h-0 flex-1 flex-col"
        >
          <DraftsQueue organizationId={organizationId} />
        </div>
      ) : (
        <div
          id="agent-panel-chat"
          role="tabpanel"
          aria-labelledby="agent-tab-chat"
          className="flex min-h-0 flex-1 flex-col"
        >
          {/* The context the chat is bound to, per the design's context strip. */}
          <div className="bg-muted/50 flex shrink-0 items-center gap-2 border-b px-3 py-2">
            <Link2 className="text-ink-faint size-2.5 shrink-0" aria-hidden />
            <span className="text-ink-faint font-mono text-[0.6875rem] font-semibold">CONTEXT</span>
            {about ? (
              <span className="bg-secondary flex min-w-0 items-center gap-1.5 rounded-[0.3125rem] px-[0.4375rem] py-[0.1875rem]">
                <Mail className="size-2.5 shrink-0 text-accent-soft" aria-hidden />
                <span
                  className="min-w-0 truncate text-[0.71875rem] font-semibold"
                  title={aboutMail?.subject}
                >
                  {aboutMail ? aboutMail.subject || '(no subject)' : 'this email'}
                </span>
                <Hint label="Remove">
                  <button
                    type="button"
                    aria-label="Remove the attached email"
                    className="text-muted-foreground hover:text-foreground rounded p-0.5"
                    onClick={detach}
                  >
                    <X className="size-2.5" aria-hidden />
                  </button>
                </Hint>
              </span>
            ) : mailbox ? (
              <span className="bg-secondary flex min-w-0 items-center gap-1.5 rounded-[0.3125rem] px-[0.4375rem] py-[0.1875rem]">
                <Inbox className="size-2.5 shrink-0 text-accent-soft" aria-hidden />
                <span className="min-w-0 truncate text-[0.71875rem] font-semibold">
                  {mask(mailbox.email)}
                </span>
              </span>
            ) : null}
            {(about || conversationId) && (
              <button
                type="button"
                className="text-ink-faint hover:text-foreground ms-auto shrink-0 text-[0.71875rem] font-semibold outline-none"
                onClick={about ? detach : startNewChat}
              >
                Clear
              </button>
            )}
          </div>
          {/* Conversation */}
          <div
            ref={scrollRef}
            role="log"
            aria-live="polite"
            aria-busy={streaming}
            className="flex-1 space-y-3 overflow-y-auto px-4 py-4"
          >
            {empty ? (
              <div className="flex h-full flex-col items-center justify-center gap-4 px-2 text-center">
                <div className="flex size-10 items-center justify-center rounded-lg bg-accent-ink/10 text-accent-ink">
                  <Sparkles className="size-5" aria-hidden />
                </div>
                <p className="text-muted-foreground max-w-64 text-sm text-balance wrap-anywhere">
                  Ask about {mailbox ? mask(mailbox.email) : 'this mailbox'}: find an email,
                  summarize a thread, draft a reply, or have mail moved out of the way.
                </p>
                {emailAccountId && (
                  <div className="flex flex-wrap justify-center gap-1.5">
                    {(about ? EMAIL_STARTERS : STARTERS).map((starter) => (
                      <button
                        key={starter.label}
                        type="button"
                        className="bg-muted hover:bg-accent focus-visible:ring-ring/50 flex h-6 items-center gap-1.5 rounded-md px-2 text-[0.71875rem] font-semibold text-muted-foreground outline-none focus-visible:ring-2"
                        onClick={() => ask(starter.label)}
                      >
                        <starter.icon className="text-accent-soft size-2.5 shrink-0" aria-hidden />
                        {starter.label}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            ) : (
              <>
                {blocks.map((block) =>
                  block.kind === 'tools' ? (
                    <ThinkingState
                      key={block.id}
                      working={false}
                      rows={block.rows}
                      done={toolsDone(block.rows.length)}
                    />
                  ) : (
                    <AgentMessageRow
                      key={block.message.id}
                      message={block.message}
                      reveal={
                        block === lastMessage &&
                        block.message.role === 'assistant' &&
                        block.message.content === freshText
                      }
                      onRevealed={() => setFreshText(undefined)}
                    />
                  )
                )}
                {actions.map((action) => (
                  <AgentActionCard key={action.id} action={action} />
                ))}
                {(streaming || liveTools.length > 0) && (
                  <ThinkingState
                    working={streaming}
                    active={status || (liveTools.length > 0 ? 'Working' : 'Thinking')}
                    done={toolsDone(liveTools.length)}
                    rows={liveTools.map((row) => ({
                      primary: toolLabel(row.name),
                      secondary: row.text,
                    }))}
                  />
                )}
                {live
                  .filter((row) => row.kind === 'action')
                  .map((row, index) => (
                    <AgentActionCard
                      key={`live-action-${index}`}
                      action={row.payload as Models.AgentAction}
                    />
                  ))}
                {turnError && (
                  <p
                    role="alert"
                    className="text-destructive bg-destructive/5 rounded-lg px-3 py-2 text-xs"
                  >
                    {turnError}
                  </p>
                )}
              </>
            )}
          </div>

          {/* Composer */}
          <div className="shrink-0 border-t p-3">
            <PromptBar
              value={input}
              onChange={setInput}
              onSend={() => void send()}
              busy={streaming}
              onStop={stop}
              disabled={!emailAccountId}
              inputRef={inputRef}
              label="Message the assistant"
              placeholder={promptPlaceholder(emailAccountId, about, mailbox && mask(mailbox.email))}
              commands={[...skillCommands, ...(about ? EMAIL_QUICK_PROMPTS : QUICK_PROMPTS)]}
              models={personas}
              model={activeBotId}
              onModelChange={setActiveBotId}
              modelLabel="Speak as"
            />
            <p className="text-muted-foreground mt-1.5 px-0.5 text-[0.75rem]">
              Enter to send, Shift+Enter for a new line, / for quick prompts. Nothing goes out until
              you approve it.
            </p>
          </div>
        </div>
      )}
    </div>
  )
}

function findBotName(bots: Models.AgentBot[], id?: string | null): string | undefined {
  return bots.find((bot) => bot.id === id)?.name
}

/** The automation's review queue: drafted replies waiting to be sent. */
function DraftsQueue({ organizationId }: { organizationId?: string }) {
  const drafts = useQuery(queries.agent.drafts(organizationId, 'pending'))
  const { bots } = useActiveAgentBot()
  const botName = (id?: string | null) => findBotName(bots, id)
  const approve = useMutation(queries.agent.approveDraft())
  const discard = useMutation(queries.agent.discardDraft())

  // Only the draft being decided waits; the rest of the queue stays usable.
  const deciding = [approve, discard].find((mutation) => mutation.isPending)?.variables

  const decide = async (decision: 'approve' | 'discard', id: string) => {
    const mutation = decision === 'approve' ? approve : discard
    try {
      await mutation.mutateAsync(id)
      toast.success(decision === 'approve' ? 'Draft sent' : 'Draft discarded')
    } catch (error) {
      toast.error(axiosErrorMessage(error))
    }
  }

  if (!organizationId) {
    return (
      <NoOrganization description="Create or switch to an organization to review its drafts." />
    )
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
          No drafts waiting. The automation drafts replies for important mail here.
        </p>
      </div>
    )
  }
  return (
    <div className="flex-1 space-y-3 overflow-y-auto p-4">
      {rows.map((draft) => (
        <div key={draft.id} className="rounded-xl border p-3" aria-busy={deciding === draft.id}>
          <div className="flex items-center gap-2">
            <p className="min-w-0 flex-1 truncate text-sm font-medium" title={draft.subject}>
              {draft.subject}
            </p>
            {botName(draft.agent_bot_id) && (
              <Badge variant="secondary" appearance="light" className="max-w-28 shrink-0">
                <span className="truncate">{botName(draft.agent_bot_id)}</span>
              </Badge>
            )}
          </div>
          <p className="text-muted-foreground mt-0.5 truncate text-xs">To: {draft.to.join(', ')}</p>
          <p className="text-muted-foreground mt-1 line-clamp-3 whitespace-pre-line text-xs">
            {draft.text}
          </p>
          <div className="mt-3 flex gap-2">
            <Button
              size="sm"
              className="h-7"
              disabled={deciding === draft.id}
              onClick={() => void decide('approve', draft.id)}
            >
              Approve &amp; send
            </Button>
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
      ))}
    </div>
  )
}

function AgentMessageRow({
  message,
  reveal = false,
  onRevealed,
}: {
  message: Models.AgentMessage
  /** this turn's answer: reveal it word by word once */
  reveal?: boolean
  onRevealed?: () => void
}) {
  if (message.role === 'user') {
    return (
      <div className="flex justify-end">
        <div className="border-accent-ink/25 bg-accent-ink/8 max-w-[85%] rounded-[0.625rem] rounded-br-sm border px-[0.6875rem] py-2 text-[0.75rem] text-foreground">
          {message.content}
        </div>
      </div>
    )
  }
  return (
    <div className="bg-card border-border/60 max-w-[92%] rounded-[0.625rem] rounded-bl-sm border px-[0.6875rem] py-2.5 text-[0.75rem]">
      <StreamingText
        text={message.content}
        animate={reveal}
        onDone={reveal ? onRevealed : undefined}
        render={(text) => <Markdown>{text}</Markdown>}
      />
    </div>
  )
}

function AgentActionCard({ action }: { action: Models.AgentAction }) {
  const approve = useMutation(queries.agent.approveAction())
  const deny = useMutation(queries.agent.denyAction())

  const decide = async (decision: 'approve' | 'deny') => {
    const mutation = decision === 'approve' ? approve : deny
    try {
      await mutation.mutateAsync(action.id)
      toast.success(decision === 'approve' ? 'Mail sent' : 'Proposal discarded')
    } catch (error) {
      toast.error(axiosErrorMessage(error))
    }
  }

  const to = (action.payload.to ?? []).join(', ')
  const deciding = approve.isPending || deny.isPending

  return (
    <div className="rounded-xl border border-accent-ink/30 bg-accent-ink/6 p-3">
      <div className="flex items-center gap-2">
        <Badge variant="secondary" appearance="light">
          {ACTION_LABELS[action.kind]}
        </Badge>
        <span
          className="min-w-0 flex-1 truncate text-xs font-medium"
          title={action.payload.subject}
        >
          {action.payload.subject}
        </span>
        {action.status !== 'pending' && (
          <Badge variant={STATUS_VARIANTS[action.status]} appearance="light">
            {STATUS_LABELS[action.status]}
          </Badge>
        )}
      </div>
      <p className="text-muted-foreground mt-1 truncate text-xs">To: {to}</p>
      {(action.payload.text || action.payload.note) && (
        <p className="text-muted-foreground mt-1 line-clamp-3 whitespace-pre-line text-xs">
          {action.payload.text || action.payload.note}
        </p>
      )}
      {action.error && <p className="text-destructive mt-1 text-xs">{action.error}</p>}
      {action.status === 'pending' && (
        <div className="mt-3 flex gap-2">
          <Button
            size="sm"
            className="h-7"
            disabled={deciding}
            onClick={() => void decide('approve')}
          >
            Approve &amp; send
          </Button>
          <Button
            size="sm"
            variant="ghost"
            className="h-7"
            disabled={deciding}
            onClick={() => void decide('deny')}
          >
            Deny
          </Button>
        </div>
      )}
    </div>
  )
}
