import { useAppForm } from '@montara-mail/shared/hooks'
import { toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { Button } from '@montara-mail/shared/ui/button'
import { Input } from '@montara-mail/shared/ui/input'
import { Label } from '@montara-mail/shared/ui/label'
import { useStore } from '@tanstack/react-form'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Trash2, TriangleAlert } from 'lucide-react'
import { toast } from 'sonner'

import SectionHeading from '@/components/block/common/section-heading'
import { SettingsCard, SettingsPage } from '@/components/block/common/settings-card'
import { queries } from '@/lib/api/queries'
import { clearAuthTokens } from '@/lib/auth/token-storage'
import { getQueryClient } from '@/lib/providers/react-query'

/** What the deletion takes with it, said before anything is typed. */
function PermanentNotice() {
  return (
    <div className="border-destructive/20 bg-destructive/4 flex items-start gap-3.5 rounded-lg border p-[1.125rem]">
      <span className="bg-destructive/12 text-danger-soft grid size-[2.125rem] shrink-0 place-items-center rounded-[0.5625rem]">
        <TriangleAlert className="size-4" aria-hidden />
      </span>
      <div className="grid gap-1">
        <h2 className="text-danger-soft text-[0.875rem] leading-[1.125rem] font-bold">
          This action is permanent
        </h2>
        <p className="text-muted-foreground text-[0.78125rem] leading-4 text-pretty">
          Deleting your account removes all mailboxes, messages, API keys, agent bots and billing
          history. Domains and mail delivered elsewhere stay untouched.
        </p>
      </div>
    </div>
  )
}

/**
 * The account's own deletion. The button stays disabled until the typed
 * address is the account's, so a stray click cannot finish it. The account's
 * sessions end with it, so the app signs out on success.
 */
export default function DeleteAccountSettings() {
  const navigate = useNavigate()
  const remove = useMutation(queries.profile.deleteAccount())
  const { data: me } = useQuery(queries.auth.profile())

  const account = me?.user?.email ?? ''

  const form = useAppForm({
    defaultValues: { email: '' },
    onSubmit: async ({ value }) => {
      const typed = value.email.trim()
      if (!typed || typed.toLowerCase() !== account.toLowerCase()) return

      try {
        await remove.mutateAsync(typed)
      } catch (error) {
        toastAxiosError(error)
        return
      }
      // The account's sessions ended with it, this one included.
      clearAuthTokens()
      getQueryClient().clear()
      toast.success('Your account and its data are deleted')
      await navigate({ to: '/sign-in', replace: true })
    },
  })

  const email = useStore(form.store, (state) => state.values.email)
  const isSubmitting = useStore(form.store, (state) => state.isSubmitting)
  const typed = email.trim()
  const confirmed = typed !== '' && typed.toLowerCase() === account.toLowerCase()
  // A disabled button with no reason reads as broken; the input says why.
  const mismatch = typed !== '' && !confirmed

  return (
    <SettingsPage>
      <SectionHeading
        title="Delete account"
        description="Permanently remove your account and all of its data. This can't be undone."
      />
      <div className="grid gap-[1.25rem]">
        <PermanentNotice />

        <SettingsCard
          icon={Trash2}
          tone="danger"
          body="form"
          title="Confirm deletion"
          description="Type your account email to enable the button."
        >
          <form
            className="grid gap-3"
            onSubmit={(event) => {
              event.preventDefault()
              if (confirmed) void form.handleSubmit()
            }}
          >
            <form.Field
              name="email"
              children={(field) => (
                <div className="grid gap-1.5">
                  <Label
                    htmlFor="confirm-account-email"
                    className="text-[0.78125rem] leading-4 font-semibold"
                  >
                    Account email
                  </Label>
                  <Input
                    id="confirm-account-email"
                    name={field.name}
                    type="email"
                    autoComplete="off"
                    spellCheck={false}
                    placeholder={account || 'you@example.com'}
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(event) => field.handleChange(event.target.value)}
                    aria-invalid={mismatch}
                    aria-describedby="confirm-account-email-hint"
                    className="border-border placeholder:text-ink-3 h-[2.375rem] text-[0.84375rem] focus-visible:border-ring"
                  />
                  {/* The card's description already says how to enable the button. */}
                  <span id="confirm-account-email-hint" className="sr-only">
                    Type the email you signed up with to enable the delete button.
                  </span>
                </div>
              )}
            />

            <div className="flex flex-wrap items-center justify-end gap-2.5">
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="text-muted-foreground h-8 rounded-[0.5rem]! px-3.5 text-[0.78125rem] font-semibold pointer-coarse:h-11"
                onClick={() => navigate({ to: '/settings' })}
              >
                Cancel
              </Button>
              <form.AppForm>
                <form.SubmitButton
                  icon={Trash2}
                  label={isSubmitting ? 'Deleting…' : 'Delete account'}
                  disabled={!confirmed}
                  className="bg-destructive text-destructive-foreground hover:bg-destructive/90 h-8 gap-1.5 rounded-[0.5rem]! border-transparent px-3.5 text-[0.78125rem] font-semibold pointer-coarse:h-11 [&_svg]:size-3"
                />
              </form.AppForm>
            </div>
          </form>
        </SettingsCard>
      </div>
    </SettingsPage>
  )
}
