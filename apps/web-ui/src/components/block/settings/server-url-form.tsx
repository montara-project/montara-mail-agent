import { useAppForm } from '@montara-mail/shared/hooks'
import { requiredString } from '@montara-mail/shared/lib/validation'
import { Button } from '@montara-mail/shared/ui/button'
import { FieldDescription } from '@montara-mail/shared/ui/field'
import { useStore } from '@tanstack/react-form'
import { toast } from 'sonner'
import z from 'zod'

import SectionCard from '@/components/block/common/section-card'
import {
  checkServer,
  DEFAULT_SERVER_URL,
  normalizeServerURL,
  SERVER_URL,
  switchServer,
} from '@/lib/api/server-url'

const SERVER_URL_PATTERN = /^https?:\/\/[^\s/]+/

const ServerURLSchema = z.object({
  url: requiredString('server URL').refine(
    (value) => SERVER_URL_PATTERN.test(normalizeServerURL(value)),
    'Enter a valid http:// or https:// server URL.'
  ),
})

/**
 * The Montara server this Community Edition browser uses: the one serving this
 * app, or another one. Switching checks the server answers, then signs out.
 */
export function ServerURLForm({
  onCancel,
  autoFocus,
}: {
  onCancel?: () => void
  autoFocus?: boolean
}) {
  const form = useAppForm({
    defaultValues: { url: SERVER_URL },
    validators: { onSubmit: ServerURLSchema, onChange: ServerURLSchema },
    onSubmit: async ({ value }) => {
      const target = normalizeServerURL(value.url)
      if (target === SERVER_URL) return
      try {
        await checkServer(target)
        switchServer(target)
      } catch (error) {
        toast.error(error instanceof Error ? error.message : 'An error occurred')
      }
    },
  })

  const url = useStore(form.store, (state) => state.values.url)
  const isSubmitting = useStore(form.store, (state) => state.isSubmitting)
  const next = normalizeServerURL(url)
  const valid = SERVER_URL_PATTERN.test(next)

  return (
    <form
      className="grid max-w-xl gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (valid && next !== SERVER_URL) void form.handleSubmit()
      }}
    >
      <div className="grid gap-1.5">
        <form.AppField
          name="url"
          children={(field) => (
            <field.TextField
              label="Server URL"
              autoFocus={autoFocus}
              inputMode="url"
              autoComplete="url"
              placeholder={DEFAULT_SERVER_URL}
            />
          )}
        />
        <FieldDescription>
          Where your Montara server runs, e.g. https://mail.example.com. The default is{' '}
          {DEFAULT_SERVER_URL}. Switching signs you out; sign in with your account on that server.
        </FieldDescription>
      </div>
      <div className="flex flex-wrap gap-2">
        <form.AppForm>
          <form.SubmitButton
            label={isSubmitting ? 'Checking...' : 'Use this server'}
            disabled={!valid || next === SERVER_URL}
            className="h-9 px-4"
          />
        </form.AppForm>
        {SERVER_URL !== DEFAULT_SERVER_URL && (
          <Button
            type="button"
            variant="outline"
            disabled={isSubmitting}
            onClick={() => switchServer(null)}
          >
            Use the default
          </Button>
        )}
        {onCancel && (
          <Button type="button" variant="ghost" disabled={isSubmitting} onClick={onCancel}>
            Cancel
          </Button>
        )}
      </div>
    </form>
  )
}

export default function ServerSettings() {
  return (
    <SectionCard
      title="Self hosted"
      description={
        SERVER_URL === DEFAULT_SERVER_URL
          ? `This browser uses the server that serves this app, ${SERVER_URL}.`
          : `This browser uses another server, ${SERVER_URL}.`
      }
    >
      <ServerURLForm />
    </SectionCard>
  )
}
