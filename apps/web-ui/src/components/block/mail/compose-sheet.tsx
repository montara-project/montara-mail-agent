import { useAppForm } from '@montara-mail/shared/hooks'
import { toastProgress } from '@montara-mail/shared/lib/axios-error'
import { Button } from '@montara-mail/shared/ui/button'
import { Input } from '@montara-mail/shared/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@montara-mail/shared/ui/select'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@montara-mail/shared/ui/sheet'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useStore } from '@tanstack/react-form'
import { useMutation } from '@tanstack/react-query'
import { Minus, X } from 'lucide-react'
import React from 'react'

import type { Models } from '@/lib/api/models'

import Hint from '@/components/block/common/hint'
import { useHideEmails } from '@/hooks/use-hide-emails'
import { parseRecipients, recipientProblem } from '@/lib/api/dtos/mail/recipients'
import { queries } from '@/lib/api/queries'

import type { Draft, Reply } from './mail-editor'

const MailEditor = React.lazy(() => import('./mail-editor'))

const EMPTY = { from: '', to: '', cc: '', subject: '' }

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="border-border/60 grid grid-cols-[3.5rem_1fr] items-center gap-2.5 border-b px-[1.125rem] py-[0.6875rem]">
      <span className="text-ink-3 text-[0.78125rem] font-semibold">{label}</span>
      {children}
    </div>
  )
}

/** The design's borderless field: the row border does the framing. */
const bareField =
  'h-auto border-0 bg-transparent px-0 text-[0.84375rem] shadow-none focus-visible:ring-[0.1875rem] focus-visible:ring-ring/30 focus-visible:border-0'

/**
 * A new mail from one of the organization's accounts. It closes only through
 * its own buttons: Close (or Escape in the editor) keeps the draft for the
 * next open, Discard drops it. A stray click outside or Escape would otherwise lose the text.
 */
export default function ComposeSheet({
  open,
  onOpenChange,
  accounts,
  defaultAccountId,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** The accounts it can send from. */
  accounts?: Models.EmailAccount[]
  /** The mailbox open behind it, picked until the user picks another. */
  defaultAccountId?: string
}) {
  const [showCc, setShowCc] = React.useState(false)
  const [draft, setDraft] = React.useState<Draft | null>(null)
  const [problem, setProblem] = React.useState<string | null>(null)
  const [attachments, setAttachments] = React.useState<File[]>([])
  const send = useMutation(queries.emailAccounts.send())
  // Reads the editor's text, so Minus keeps the draft as Save draft does.
  const snapshot = React.useRef<(() => Draft | null) | null>(null)
  const pendingBodyRef = React.useRef<Reply | null>(null)
  const close = () => {
    // The editor may still be loading; then there is nothing new to keep.
    if (snapshot.current) setDraft(snapshot.current())
    onOpenChange(false)
  }
  const { mask } = useHideEmails()

  // Stable while open: the editor reloads its content whenever this changes.
  const initial = React.useMemo(() => (draft ? { state: draft.state } : {}), [draft])

  const discard = () => {
    form.reset()
    setDraft(null)
    setShowCc(false)
    setProblem(null)
    setAttachments([])
    onOpenChange(false)
  }

  const form = useAppForm({
    defaultValues: EMPTY,
    onSubmit: async ({ value }) => {
      const body = pendingBodyRef.current
      pendingBodyRef.current = null
      if (!body) return

      const to = parseRecipients(value.to)
      const cc = parseRecipients(value.cc)
      const accountId = value.from || defaultAccountId
      const found = accountId ? recipientProblem(to, cc) : 'Connect an email account to send from.'
      setProblem(found)
      if (found) return

      const progress = toastProgress('Sending...')
      try {
        await send.mutateAsync({
          accountId: accountId!,
          body: {
            to,
            cc: cc.length > 0 ? cc : undefined,
            subject: value.subject.trim(),
            text: body.text,
            html: body.html,
            attachments,
          },
        })
        progress.success('Mail sent')
        discard()
      } catch (err) {
        progress.error(err)
      }
    },
  })

  const from = useStore(form.store, (state) => state.values.from)
  const fromId = from || defaultAccountId

  const submit = (body: Reply) => {
    pendingBodyRef.current = body
    void form.handleSubmit()
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        size="xl"
        showCloseButton={false}
        className="bg-card w-full gap-0"
        aria-describedby={undefined}
        onEscapeKeyDown={(e) => e.preventDefault()}
        onInteractOutside={(e) => e.preventDefault()}
      >
        <SheetHeader className="flex-row items-center justify-between border-b px-[1.125rem] py-[0.8125rem]">
          <SheetTitle className="text-sm font-bold">New message</SheetTitle>
          <div className="flex items-center gap-1.5">
            <Hint label="Close and keep the draft">
              <Button
                variant="ghost"
                size="icon"
                className="bg-muted hover:bg-accent size-6 rounded-md shadow-none [&_svg]:size-3"
                aria-label="Close and keep the draft"
                onClick={close}
              >
                <Minus />
              </Button>
            </Hint>
            <Hint label="Discard draft">
              <Button
                variant="ghost"
                size="icon"
                className="bg-muted hover:bg-accent size-6 rounded-md shadow-none [&_svg]:size-3"
                aria-label="Discard draft"
                disabled={send.isPending}
                onClick={discard}
              >
                <X />
              </Button>
            </Hint>
          </div>
        </SheetHeader>
        <div className="border-border/60 grid border-b">
          <Row label="From">
            {accounts?.length ? (
              <form.Field
                name="from"
                children={(field) => (
                  <Select
                    value={fromId}
                    onValueChange={field.handleChange}
                    indicatorPosition="right"
                  >
                    <SelectTrigger
                      aria-label="From"
                      className="h-auto w-full justify-start gap-2 border-0 bg-transparent p-0 text-[0.84375rem] shadow-none focus-visible:ring-[0.1875rem] focus-visible:ring-ring/30 [&>span]:min-w-0 [&>span]:flex-1 [&>span]:text-start [&>span]:break-all"
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent position="popper">
                      {accounts.map((account) => (
                        <SelectItem key={account.id} value={account.id}>
                          {mask(
                            account.label === account.email
                              ? account.email
                              : `${account.label} <${account.email}>`
                          )}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              />
            ) : (
              <span className="text-muted-foreground text-[0.84375rem]">
                No email account connected
              </span>
            )}
          </Row>
          <Row label="To">
            <div className="flex items-center gap-2">
              <form.Field
                name="to"
                children={(field) => (
                  <Input
                    aria-label="To"
                    placeholder="name@example.com, other@example.com"
                    autoComplete="off"
                    className={bareField}
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(e) => field.handleChange(e.target.value)}
                  />
                )}
              />
              {!showCc && (
                <Button
                  variant="ghost"
                  size="sm"
                  className="text-muted-foreground hover:text-foreground h-auto px-1 py-0.5 text-[0.78125rem] font-semibold"
                  onClick={() => setShowCc(true)}
                >
                  Cc
                </Button>
              )}
            </div>
          </Row>
          {showCc && (
            <Row label="Cc">
              <form.Field
                name="cc"
                children={(field) => (
                  <Input
                    aria-label="Cc"
                    autoComplete="off"
                    className={bareField}
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(e) => field.handleChange(e.target.value)}
                  />
                )}
              />
            </Row>
          )}
          <Row label="Subject">
            <form.Field
              name="subject"
              children={(field) => (
                <Input
                  aria-label="Subject"
                  className={bareField}
                  value={field.state.value}
                  onBlur={field.handleBlur}
                  onChange={(e) => field.handleChange(e.target.value)}
                />
              )}
            />
          </Row>
          {problem && (
            <p role="alert" className="text-destructive text-sm">
              {problem}
            </p>
          )}
        </div>
        {/* The editor takes the rest of the sheet; its text scrolls on its own. */}
        <div className="min-h-0 flex-1 px-[1.125rem] py-4">
          <React.Suspense
            fallback={
              <div className="grid gap-2" aria-busy="true">
                <Skeleton className="h-7 w-40" />
                <Skeleton className="h-28 w-full" />
              </div>
            }
          >
            <MailEditor
              fill
              initial={initial}
              placeholder="Write your message..."
              cancelLabel="Save draft"
              onCancel={(next) => {
                setDraft(next)
                onOpenChange(false)
              }}
              onSend={submit}
              sending={send.isPending}
              attachments={attachments}
              onAttachmentsChange={setAttachments}
              snapshotRef={snapshot}
            />
          </React.Suspense>
        </div>
      </SheetContent>
    </Sheet>
  )
}
