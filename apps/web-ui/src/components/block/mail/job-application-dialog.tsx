import { parseDto } from '@montara-mail/shared/dtos'
import { useAppForm } from '@montara-mail/shared/hooks'
import { axiosErrorMessage, toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { Button } from '@montara-mail/shared/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@montara-mail/shared/ui/dialog'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'

import { useActiveAgentBot } from '@/hooks/use-active-agent-bot'
import { useHideEmails } from '@/hooks/use-hide-emails'
import {
  type JobApplicationDto,
  JobApplicationSchema,
} from '@/lib/api/dtos/mail/job-application/schema'
import { queries } from '@/lib/api/queries'

/** Why no application can be drafted yet: there is no CV, or the list could not be loaded. */
function ResumeNotice() {
  const { data: resumes, error, refetch } = useQuery(queries.resumes.list())
  if (resumes?.length) return null
  return (
    <div role="status" className="bg-muted rounded-lg border p-3 text-sm empty:hidden">
      {!resumes && error && (
        <>
          {axiosErrorMessage(error)}{' '}
          <button
            type="button"
            className="underline underline-offset-2"
            onClick={() => void refetch()}
          >
            Try again
          </button>
        </>
      )}
      {resumes && (
        <>
          The draft is written from your CV.{' '}
          <Link to="/settings/profile" className="font-medium underline underline-offset-2">
            Upload your CV in your profile
          </Link>{' '}
          first.
        </>
      )}
    </div>
  )
}

/** Asks for a job application: the AI drafts it into the queue, where the user reviews it. */
export default function JobApplicationDialog({
  accounts,
  defaultAccountId,
  onClose,
}: {
  accounts: Models.EmailAccount[]
  defaultAccountId?: string
  onClose: () => void
}) {
  const { mask } = useHideEmails()
  const { activeBotId } = useActiveAgentBot()
  const { data: resumes = [] } = useQuery(queries.resumes.list())
  const draft = useMutation(queries.emailAccounts.draftApplication())

  const defaultValues: JobApplicationDto = {
    from: defaultAccountId ?? accounts[0]?.id ?? '',
    to: '',
    // The newest until the user picks another. The list may still be loading.
    resume_id: resumes[0]?.id ?? '',
    job_post: '',
    notes: '',
  }
  const form = useAppForm({
    defaultValues,
    validators: { onSubmit: JobApplicationSchema, onChange: JobApplicationSchema },
    onSubmit: async ({ value }) => {
      try {
        const { from, ...body } = parseDto(JobApplicationSchema, value)
        await draft.mutateAsync({
          accountId: from,
          body: { ...body, agent_bot_id: activeBotId || undefined },
        })
        toast.success('Draft ready. Review it before you send it.')
        onClose()
      } catch (error) {
        toastAxiosError(error)
      }
    },
  })

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      {/* A stray click outside or Escape would lose a pasted job post. */}
      <DialogContent
        className="gap-0 p-0 sm:max-w-lg"
        onInteractOutside={(e) => e.preventDefault()}
        onEscapeKeyDown={(e) => e.preventDefault()}
      >
        <form
          onSubmit={(e) => {
            e.preventDefault()
            form.handleSubmit()
          }}
        >
          <div className="grid max-h-[calc(100svh-9rem)] gap-4 overflow-y-auto p-6">
            <div className="grid gap-1.5 pe-8">
              <DialogTitle>New job application</DialogTitle>
              <DialogDescription>
                The AI drafts the email from your CV and the job post. It waits in AI Drafts until
                you review and send it.
              </DialogDescription>
            </div>
            <ResumeNotice />
            <form.AppField
              name="from"
              children={(field) => (
                <field.SelectField
                  asterisk
                  label="Send from"
                  options={accounts.map((account) => ({
                    value: account.id,
                    label: mask(account.email),
                  }))}
                />
              )}
            />
            <form.AppField
              name="to"
              children={(field) => (
                <field.TextField
                  asterisk
                  label="Recruiter email"
                  placeholder="hr@company.com"
                  inputMode="email"
                  autoComplete="off"
                />
              )}
            />
            {resumes.length > 0 && (
              <form.AppField
                name="resume_id"
                children={(field) => (
                  <field.SelectField
                    asterisk
                    label="CV"
                    options={resumes.map((resume) => ({ value: resume.id, label: resume.name }))}
                  />
                )}
              />
            )}
            <form.AppField
              name="job_post"
              children={(field) => (
                <field.TextareaField
                  asterisk
                  label="Job post"
                  rows={8}
                  className="max-h-72"
                  placeholder="Paste the whole job post, including how to apply."
                />
              )}
            />
            <form.AppField
              name="notes"
              children={(field) => (
                <field.TextareaField
                  label="Notes"
                  rows={2}
                  placeholder="Anything to mention, e.g. your start date or expected salary."
                />
              )}
            />
          </div>
          <div className="flex justify-end gap-2 border-t p-4">
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <form.AppForm>
              <form.SubmitButton label="Write draft" disabled={resumes.length === 0} />
            </form.AppForm>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
