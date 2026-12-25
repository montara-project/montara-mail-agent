import { useAppForm } from '@montara-mail/shared/hooks'
import { toastAxiosError, toastProgress } from '@montara-mail/shared/lib/axios-error'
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
import { useMutation, useQuery } from '@tanstack/react-query'
import { isAxiosError } from 'axios'
import { Minus, X } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'
import type { MailSendBody } from '@/lib/api/services/types/email-account'

import Hint from '@/components/block/common/hint'
import { useHideEmails } from '@/hooks/use-hide-emails'
import { parseRecipients, recipientProblem } from '@/lib/api/dtos/mail/recipients'
import { queries } from '@/lib/api/queries'
import { getQueryClient } from '@/lib/providers/react-query'

import type { Draft, Reply } from './mail-editor'

const MailEditor = React.lazy(() => import('./mail-editor'))

const EMPTY = { from: '', to: '', cc: '', subject: '' }

/** A fact the AI was not given and marked for the user to fill in. */
const UNFILLED = /\[add:/i

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="border-border/60 grid grid-cols-[3.5rem_1fr] items-center gap-2.5 border-b px-[1.125rem] py-[0.6875rem]">
      <span className="text-ink-3 text-[0.78125rem] font-semibold">{label}</span>
      {children}
    </div>
  )
}

/**
 * The CV a reviewed application was written from, as a file to send along.
 * Only its owner may read it, so other members attach one themselves.
 */
function useApplicationCV(review?: Models.AgentDraft) {
  const { data: me } = useQuery(queries.auth.profile())
  const own = !!review?.created_by && review.created_by === me?.user.id
  return useQuery(queries.resumes.file(own ? review.resume_id : null))
}

/** The design's borderless field: the row border does the framing. */
const bareField =
  'h-auto border-0 bg-transparent px-0 text-[0.84375rem] shadow-none focus-visible:ring-[0.1875rem] focus-visible:ring-ring/30 focus-visible:border-0'

/**
 * A new mail from one of the organization's accounts. It closes only through
 * its own buttons: Close (or Escape in the editor) keeps the draft for the
 * next open, Discard drops it. A stray click outside or Escape would otherwise lose the text.
 * With `review`, it opens a draft of the review queue instead: saving and sending go there.
 */
export default function ComposeSheet({
  open,
  onOpenChange,
  accounts,
  defaultAccountId,
  review,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** The accounts it can send from. */
  accounts?: Models.EmailAccount[]
  /** The mailbox open behind it, picked until the user picks another. */
  defaultAccountId?: string
  /** A queued job application to edit, save or send. Its mailbox is fixed. */
  review?: Models.AgentDraft
}) {
  const [showCc, setShowCc] = React.useState(!!review?.cc?.length)
  const [draft, setDraft] = React.useState<Draft | null>(null)
  const [problem, setProblem] = React.useState<string | null>(null)
  const [picked, setPicked] = React.useState<File[]>([])
  const cv = useApplicationCV(review)
  const [cvRemoved, setCvRemoved] = React.useState(false)
  // The CV joins what the user picked once it is loaded, unless they took it off.
  const attachments = cv.data && !cvRemoved ? [cv.data, ...picked] : picked
  const setAttachments = (files: File[]) => {
    if (cv.data) setCvRemoved(!files.includes(cv.data))
    setPicked(files.filter((file) => file !== cv.data))
  }
  // The version of the reviewed draft these edits were made to.
  const version = React.useRef(review?.updated_at)
  // A failed send has saved the edits already.
  const [saved, setSaved] = React.useState(false)
  // The user was told once that the application goes out without a file.
  const warnedNoFile = React.useRef(false)
  const compose = useMutation(queries.emailAccounts.send())
  const approve = useMutation(queries.agent.approveDraft())
  const update = useMutation(queries.agent.updateDraft())
  const busy = compose.isPending || approve.isPending || update.isPending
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
  const initial = React.useMemo(() => {
    if (draft) return { state: draft.state }
    return review ? { html: review.html, text: review.text } : {}
  }, [draft, review])

  const discard = () => {
    form.reset()
    setDraft(null)
    setShowCc(false)
    setProblem(null)
    setPicked([])
    onOpenChange(false)
  }

  const form = useAppForm({
    defaultValues: review
      ? {
          from: review.email_account_id,
          to: review.to.join(', '),
          cc: review.cc?.join(', ') ?? '',
          subject: review.subject,
        }
      : EMPTY,
    onSubmit: async ({ value }) => {
      const body = pendingBodyRef.current
      pendingBodyRef.current = null
      if (!body) return

      const to = parseRecipients(value.to)
      const cc = parseRecipients(value.cc)
      const accountId = value.from || defaultAccountId
      let found = accountId ? recipientProblem(to, cc) : 'Connect an email account to send from.'
      if (!found && review && (UNFILLED.test(body.text) || UNFILLED.test(value.subject))) {
        found = 'Fill in or remove the [add: ...] parts before you send.'
      }
      if (!found && cv.isLoading) found = 'Your CV is still being attached. Try again in a moment.'
      if (!found && review && attachments.length === 0 && !warnedNoFile.current) {
        warnedNoFile.current = true
        found = 'No CV is attached. Attach one, or choose Send again to send it without.'
      }
      setProblem(found)
      if (found) return

      const progress = toastProgress('Sending...')
      const mail = {
        to,
        cc: cc.length > 0 ? cc : undefined,
        subject: value.subject.trim(),
        text: body.text,
        html: body.html,
        attachments,
      }
      try {
        if (review) {
          await approve.mutateAsync({
            id: review.id,
            body: { ...mail, updated_at: version.current },
          })
        } else await compose.mutateAsync({ accountId: accountId!, body: mail })
        progress.success(review ? 'Application sent' : 'Mail sent')
        discard()
      } catch (err) {
        progress.error(err)
        if (review && isAxiosError(err) && err.response?.status === 502)
          await reopened(review, mail)
      }
    },
  })

  /**
   * After the mail server refused it, the draft waits again with these edits in
   * it, as a new version. It must hold exactly what was sent: a 502 can also
   * come from a proxy before the API saw anything, and somebody else's version
   * taken for ours would be overwritten by the next save.
   */
  const reopened = async ({ id, organization_id }: Models.AgentDraft, mail: MailSendBody) => {
    try {
      const { data } = await getQueryClient().fetchQuery({
        ...queries.agent.drafts(organization_id, 'pending'),
        staleTime: 0,
      })
      const current = data.find((row) => row.id === id)
      const same =
        current?.text === mail.text &&
        (current.html ?? '') === mail.html &&
        current.subject === mail.subject &&
        current.to.join() === mail.to.join() &&
        (current.cc ?? []).join() === (mail.cc ?? []).join()
      if (!same) return
      version.current = current.updated_at
      setSaved(true)
    } catch {
      // The old version stays, so the next try is answered with a conflict.
    }
  }

  /** Keeps the edits of a reviewed draft in the queue. */
  const saveReview = async (id: string, next: Draft | null) => {
    const { to: toLine, cc: ccLine, subject } = form.state.values
    const to = parseRecipients(toLine)
    const cc = parseRecipients(ccLine)
    const found = next ? recipientProblem(to, cc) : 'Write a message before you save the draft.'
    setProblem(found)
    if (found || !next) return
    try {
      await update.mutateAsync({
        id,
        body: {
          to,
          cc: cc.length > 0 ? cc : undefined,
          subject: subject.trim(),
          text: next.text,
          html: next.html,
          updated_at: version.current,
        },
      })
      toast.success('Draft saved')
      onOpenChange(false)
    } catch (err) {
      toastAxiosError(err)
    }
  }

  const from = useStore(form.store, (state) => state.values.from)
  const fromId = from || defaultAccountId

  const submit = (body: Reply) => {
    pendingBodyRef.current = body
    void form.handleSubmit()
  }

  // A reviewed draft stays in the queue; only the edits made here are dropped.
  const closeLabel = saved ? 'Close' : 'Close without saving'
  const discardLabel = review ? closeLabel : 'Discard draft'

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
          <SheetTitle className="text-sm font-bold">
            {review ? 'Review job application' : 'New message'}
          </SheetTitle>
          <div className="flex items-center gap-1.5">
            {!review && (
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
            )}
            <Hint label={discardLabel}>
              <Button
                variant="ghost"
                size="icon"
                className="bg-muted hover:bg-accent size-6 rounded-md shadow-none [&_svg]:size-3"
                aria-label={discardLabel}
                disabled={busy}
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
                    disabled={!!review}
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
          {review && attachments.length === 0 && (
            <p className="text-muted-foreground px-[1.125rem] py-2 text-[0.78125rem]">
              {cv.isLoading
                ? 'Attaching your CV...'
                : `${cv.isError ? "Your CV couldn't be attached." : 'No CV attached yet.'} Use the paperclip below; files are not kept with a saved draft.`}
            </p>
          )}
          {problem && (
            <p role="alert" className="text-destructive px-[1.125rem] py-2 text-sm">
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
                if (review) {
                  if (!busy) void saveReview(review.id, next)
                  return
                }
                setDraft(next)
                onOpenChange(false)
              }}
              onSend={submit}
              sending={busy}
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
