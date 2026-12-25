import { parseDto } from '@montara-mail/shared/dtos'
import { useAppForm } from '@montara-mail/shared/hooks'
import { axiosErrorMessage, toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { monthDay } from '@montara-mail/shared/lib/date'
import { Button } from '@montara-mail/shared/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@montara-mail/shared/ui/dialog'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Download, Pencil, Trash2 } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'

import Markdown from '@/components/block/common/markdown'
import SimpleAlertDialog from '@/components/block/common/simple-alert-dialog'
import { formatBytes } from '@/lib/api/dtos/mail/attachments'
import { ResumeSchema } from '@/lib/api/dtos/settings/resume/schema'
import { queries } from '@/lib/api/queries'

/** "PDF · 82 KB · Added Dec 25, 2026". */
export function ResumeMeta({ resume }: { resume: Models.Resume }) {
  return (
    <span className="text-ink-3 text-[0.71875rem] leading-[0.875rem]">
      {resume.content_type === 'application/pdf' ? 'PDF' : 'DOCX'}
      {' · '}
      {formatBytes(resume.file_size)}
      {' · '}
      Added {monthDay(new Date(resume.created_at), true)}
    </span>
  )
}

/** Hands a file to the browser as a download. */
function save(file: File) {
  const url = URL.createObjectURL(file)
  const link = document.createElement('a')
  link.href = url
  link.download = file.name
  link.click()
  // The browser may still be reading it right after the click.
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}

function EditForm({ resume, onDone }: { resume: Models.ResumeDetail; onDone: () => void }) {
  const update = useMutation(queries.resumes.update())
  const form = useAppForm({
    defaultValues: { name: resume.name, content: resume.content },
    validators: { onSubmit: ResumeSchema, onChange: ResumeSchema },
    onSubmit: async ({ value }) => {
      try {
        await update.mutateAsync({ id: resume.id, body: parseDto(ResumeSchema, value) })
        toast.success('CV saved')
        onDone()
      } catch (error) {
        toastAxiosError(error)
      }
    },
  })

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <div className="grid max-h-[calc(100svh-12rem)] gap-4 overflow-y-auto px-6 pb-6">
        <form.AppField
          name="name"
          children={(field) => <field.TextField asterisk label="Name" autoComplete="off" />}
        />
        <form.AppField
          name="content"
          children={(field) => (
            <field.TextareaField
              asterisk
              label="CV text (Markdown)"
              rows={16}
              className="max-h-[50svh] font-mono text-xs leading-relaxed"
            />
          )}
        />
      </div>
      <div className="flex justify-end gap-2 border-t p-4">
        <Button type="button" variant="outline" onClick={onDone}>
          Cancel
        </Button>
        <form.AppForm>
          <form.SubmitButton label="Save CV" />
        </form.AppForm>
      </div>
    </form>
  )
}

/** One CV: the text the AI reads, which the user can correct, and the uploaded file. */
export default function ResumeDialog({ id, onClose }: { id: string; onClose: () => void }) {
  const { data: resume, error, refetch } = useQuery(queries.resumes.detail(id))
  const download = useMutation(queries.resumes.download())
  const remove = useMutation(queries.resumes.delete())
  const [editing, setEditing] = React.useState(false)
  const [confirming, setConfirming] = React.useState(false)

  // Only Cancel and Save leave the editor: a stray click or Escape would lose the edits.
  const keepEdits = (event: Event) => {
    if (editing) event.preventDefault()
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        className="gap-0 p-0 sm:max-w-2xl"
        showCloseButton={!editing}
        onInteractOutside={keepEdits}
        onEscapeKeyDown={keepEdits}
      >
        <div className="grid gap-1 p-6 pe-12 pb-4">
          <DialogTitle className="wrap-anywhere">{resume?.name ?? 'CV'}</DialogTitle>
          <DialogDescription>
            {editing
              ? 'Correct what the conversion got wrong. The uploaded file stays as it is.'
              : 'The text the AI reads, converted from your file.'}
          </DialogDescription>
          {resume && <ResumeMeta resume={resume} />}
        </div>
        {!resume && !error && <Skeleton className="mx-6 mb-6 h-56" />}
        {!resume && error && (
          <div role="alert" className="grid justify-items-center gap-3 p-6 text-center text-sm">
            <p className="text-destructive">{axiosErrorMessage(error)}</p>
            <Button variant="outline" size="sm" onClick={() => void refetch()}>
              Try again
            </Button>
          </div>
        )}
        {resume && editing && <EditForm resume={resume} onDone={() => setEditing(false)} />}
        {resume && !editing && (
          <>
            <div className="max-h-[calc(100svh-16rem)] overflow-y-auto border-t px-6 py-4">
              {/* A PDF has no paragraphs, only lines: keep them apart. Bold is a
                  highlight in the AI's answers; in a CV it is only bold. */}
              <Markdown className="wrap-anywhere [&_p]:whitespace-pre-line [&_strong]:bg-transparent! [&_strong]:p-0! [&_strong]:text-inherit!">
                {resume.content}
              </Markdown>
            </div>
            <div className="flex flex-wrap items-center gap-2 border-t p-4">
              <Button
                variant="ghost"
                className="text-destructive hover:text-destructive me-auto"
                disabled={remove.isPending}
                onClick={() => setConfirming(true)}
              >
                <Trash2 aria-hidden />
                Delete
              </Button>
              <Button
                variant="outline"
                disabled={download.isPending}
                onClick={() => download.mutate(id, { onSuccess: save, onError: toastAxiosError })}
              >
                <Download aria-hidden />
                Download
              </Button>
              <Button onClick={() => setEditing(true)}>
                <Pencil aria-hidden />
                Edit
              </Button>
            </div>
          </>
        )}
        <SimpleAlertDialog
          title={`Delete ${resume?.name ?? 'this CV'}?`}
          description="The text and the uploaded file are deleted. Applications already drafted from it stay, but the file is no longer attached to them."
          open={confirming}
          onOpenChange={setConfirming}
          onConfirm={() =>
            remove.mutate(id, {
              onSuccess: () => {
                toast.success('CV deleted')
                onClose()
              },
              onError: toastAxiosError,
            })
          }
          confirmText="Delete"
          variant="destructive"
        />
      </DialogContent>
    </Dialog>
  )
}
