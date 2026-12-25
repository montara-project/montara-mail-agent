import { parseDto } from '@montara-mail/shared/dtos'
import { useAppForm } from '@montara-mail/shared/hooks'
import { toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { Button } from '@montara-mail/shared/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@montara-mail/shared/ui/dialog'
import { useMutation } from '@tanstack/react-query'
import { Eraser, Loader2 } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'

import SimpleAlertDialog from '@/components/block/common/simple-alert-dialog'
import { useHideEmails } from '@/hooks/use-hide-emails'
import {
  DEFAULT_PRUNE_DAYS,
  type MailPruneDto,
  MailPruneSchema,
} from '@/lib/api/dtos/settings/mail-prune/schema'
import { queries } from '@/lib/api/queries'

const dayCount = (days: number) => `${days} day${days === 1 ? '' : 's'}`

/** One mailbox's clean-up of old mail: follow the organization, its own days, or never. */
export default function MailPruneDialog({
  account,
  organization,
  onClose,
}: {
  account: Models.EmailAccount
  organization: Models.Organization
  onClose: () => void
}) {
  const { mask } = useHideEmails()
  const update = useMutation(queries.emailAccounts.setPrune())
  const prune = useMutation(queries.emailAccounts.prune())
  const [confirming, setConfirming] = React.useState(false)

  const inherited = organization.prune_days
  // What "Prune now" runs with: the saved setting, not the one being edited.
  const savedDays = account.prune_days ?? inherited ?? 0
  const defaultValues: MailPruneDto = {
    mode: account.prune_days == null ? 'inherit' : account.prune_days ? 'custom' : 'off',
    days: String(account.prune_days || inherited || DEFAULT_PRUNE_DAYS),
  }

  const form = useAppForm({
    defaultValues,
    validators: { onSubmit: MailPruneSchema, onChange: MailPruneSchema },
    onSubmit: async ({ value }) => {
      try {
        const { mode, days } = parseDto(MailPruneSchema, value)
        await update.mutateAsync({
          id: account.id,
          prune_days: { inherit: null, off: 0, custom: Number(days) }[mode],
        })
        // The saved values are the new baseline, which turns "Prune now" on.
        form.reset(value)
        toast.success('Clean-up saved')
      } catch (error) {
        toastAxiosError(error)
      }
    },
  })

  // Awaited: mutate's own callbacks are dropped when the dialog closes first.
  const pruneNow = async () => {
    try {
      const { deleted } = await prune.mutateAsync(account.id)
      toast.success(
        deleted
          ? `${deleted} mail${deleted === 1 ? '' : 's'} removed from Montara`
          : 'Nothing to clean up'
      )
    } catch (error) {
      toastAxiosError(error)
    }
  }

  return (
    <>
      <Dialog open onOpenChange={(open) => !open && onClose()}>
        <DialogContent className="gap-0 p-0 sm:max-w-md">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              form.handleSubmit()
            }}
          >
            <div className="grid gap-4 p-6">
              <div className="grid gap-1.5 pe-8">
                <DialogTitle>Clean up {mask(account.email)}</DialogTitle>
                <DialogDescription>
                  Removes older mail from Montara once a day; your mail server keeps everything.
                  Unread, starred and important mail stays, and so do Drafts, Sent and the newest
                  mail of each folder. Only the organization&apos;s owner can change this.
                </DialogDescription>
              </div>
              <form.AppField
                name="mode"
                children={(field) => (
                  <field.SelectField
                    label="Schedule"
                    options={[
                      {
                        value: 'inherit',
                        label: `Use the organization's setting (${inherited ? dayCount(inherited) : 'off'})`,
                      },
                      { value: 'custom', label: 'Custom' },
                      { value: 'off', label: 'Never' },
                    ]}
                  />
                )}
              />
              <form.Subscribe
                selector={(state) => state.values.mode === 'custom'}
                children={(custom) =>
                  custom && (
                    <form.AppField
                      name="days"
                      children={(field) => (
                        <field.NumberField
                          asterisk
                          label="Keep mail for (days)"
                          thousandSeparator={false}
                          decimalScale={0}
                          allowNegative={false}
                        />
                      )}
                    />
                  )
                }
              />
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 border-t p-4">
              <form.Subscribe
                selector={(state) => state.isDefaultValue}
                children={(saved) => (
                  <Button
                    type="button"
                    variant="outline"
                    disabled={!saved || !savedDays || prune.isPending}
                    onClick={() => setConfirming(true)}
                  >
                    {prune.isPending ? (
                      <Loader2 className="animate-spin" aria-hidden />
                    ) : (
                      <Eraser aria-hidden />
                    )}
                    Prune now
                  </Button>
                )}
              />
              <div className="flex gap-2">
                <Button type="button" variant="outline" onClick={onClose}>
                  Close
                </Button>
                <form.AppForm>
                  <form.SubmitButton label="Save" />
                </form.AppForm>
              </div>
            </div>
          </form>
        </DialogContent>
      </Dialog>
      <SimpleAlertDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={`Remove mail older than ${dayCount(savedDays)}?`}
        description="It leaves Montara and is not synced again. The mail on your server is not touched."
        confirmText="Prune now"
        onConfirm={pruneNow}
      />
    </>
  )
}
