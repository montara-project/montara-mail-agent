import { parseDto } from '@montara-mail/shared/dtos'
import { useAppForm } from '@montara-mail/shared/hooks'
import { toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { FieldDescription } from '@montara-mail/shared/ui/field'
import { Switch } from '@montara-mail/shared/ui/switch'
import { useMutation } from '@tanstack/react-query'
import { Eraser } from 'lucide-react'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'

import { SettingsCard } from '@/components/block/common/settings-card'
import {
  DEFAULT_PRUNE_DAYS,
  type MailPruneDto,
  MailPruneSchema,
} from '@/lib/api/dtos/settings/mail-prune/schema'
import { queries } from '@/lib/api/queries'

/** The organization's clean-up of old mail; each mailbox can override it on the Accounts page. */
export default function MailPruneForm({ organization }: { organization: Models.Organization }) {
  const update = useMutation(queries.organizations.setPrune(organization.id))
  const defaultValues: MailPruneDto = {
    mode: organization.prune_days ? 'custom' : 'off',
    days: String(organization.prune_days ?? DEFAULT_PRUNE_DAYS),
  }

  const form = useAppForm({
    defaultValues,
    validators: { onSubmit: MailPruneSchema, onChange: MailPruneSchema },
    onSubmit: async ({ value }) => {
      try {
        const { mode, days } = parseDto(MailPruneSchema, value)
        await update.mutateAsync({ prune_days: mode === 'custom' ? Number(days) : null })
        toast.success(mode === 'custom' ? `Clean-up set to ${days} days` : 'Clean-up turned off')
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
      <SettingsCard
        icon={Eraser}
        tone="info"
        body="form"
        title="Clean up old mail"
        description={`Runs once a day on the mailboxes of ${organization.name}.`}
        action={
          <form.Field
            name="mode"
            children={(field) => (
              <Switch
                size="sm"
                aria-label="Clean up old mail"
                checked={field.state.value === 'custom'}
                onCheckedChange={(on) => field.handleChange(on ? 'custom' : 'off')}
              />
            )}
          />
        }
      >
        <form.Subscribe
          selector={(state) => state.values.mode === 'custom'}
          children={(on) =>
            on && (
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
        <FieldDescription>
          Removes older mail from Montara only; your mail server keeps everything. Unread, starred
          and important mail stays, and so do Drafts, Sent and the newest mail of each folder. Mail
          removed here is not synced again. Only the organization&apos;s owner can change this.
        </FieldDescription>
        <div>
          <form.AppForm>
            <form.SubmitButton
              label="Save"
              className="h-8.5 px-3.5 text-xs font-semibold pointer-coarse:h-11"
            />
          </form.AppForm>
        </div>
      </SettingsCard>
    </form>
  )
}
