import { useAppForm } from '@montara-mail/shared/hooks'
import { axiosErrorMessage } from '@montara-mail/shared/lib/axios-error'
import { cn } from '@montara-mail/shared/lib/utils'
import { Button } from '@montara-mail/shared/ui/button'
import { Field, FieldLabel } from '@montara-mail/shared/ui/field'
import { OTPCodeInput } from '@montara-mail/shared/ui/input-otp'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useStore } from '@tanstack/react-form'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Copy, Download, KeyRound, ShieldCheck } from 'lucide-react'
import { QRCodeSVG } from 'qrcode.react'
import React from 'react'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'

import { SettingsCard } from '@/components/block/common/settings-card'
import SimpleAlertScrollableDialogForm from '@/components/block/common/simple-alert-scrollable-dialog-form'
import StatusDot from '@/components/block/common/status-dot'
import {
  ConfirmPasswordField,
  useConfirmIdentityError,
} from '@/components/block/settings/confirm-identity'
import { TOTPVerifySchema } from '@/lib/api/dtos/auth/schema'
import { queries } from '@/lib/api/queries'
import { SECURITY_QUERY_KEY } from '@/lib/api/queries/profile'
import { services } from '@/lib/api/services'
import { verifyTOTP } from '@/lib/auth/email-auth'
import { getQueryClient } from '@/lib/providers/react-query'

const STATE = 'gap-[0.4375rem] text-[0.84375rem] font-semibold'
const ACTION =
  'h-8 gap-1.5 px-3 text-xs font-semibold shadow-none pointer-coarse:h-11 [&_svg]:size-[0.8125rem]'
const HINT = 'text-ink-3 text-[0.75rem] leading-[0.9375rem]'

const refreshSecurity = () => getQueryClient().invalidateQueries({ queryKey: [SECURITY_QUERY_KEY] })

/** Backup codes, shown once: each signs in once when the phone is not at hand. */
function BackupCodes({ codes }: { codes: string[] }) {
  const text = codes.join('\n')

  return (
    <div className="grid gap-3">
      <ul
        aria-label="Backup codes"
        className="bg-muted/40 grid grid-cols-2 gap-x-6 gap-y-1 rounded-md border p-3 font-mono text-sm sm:grid-cols-3"
      >
        {codes.map((code) => (
          <li key={code}>{code}</li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="secondary"
          size="sm"
          onClick={() =>
            Promise.resolve()
              .then(() => navigator.clipboard.writeText(text))
              .then(
                () => toast.success('Backup codes copied'),
                () => toast.error("Couldn't copy; select the codes instead.")
              )
          }
        >
          <Copy />
          Copy
        </Button>
        <Button type="button" variant="secondary" size="sm" asChild>
          <a
            href={`data:text/plain;charset=utf-8,${encodeURIComponent(text + '\n')}`}
            download="montara-backup-codes.txt"
          >
            <Download />
            Download
          </a>
        </Button>
      </div>
    </div>
  )
}

const TOTPCodeSchema = TOTPVerifySchema.pick({ code: true })

/**
 * Turning it on: scan the code, keep the backup codes, then confirm with a
 * first code. Until then sign-in stays as it was, so a botched scan locks no
 * one out.
 */
function Setup({ setup, onClose }: { setup: Models.TOTPSetup; onClose: () => void }) {
  const secret = React.useMemo(() => new URL(setup.totp_uri).searchParams.get('secret'), [setup])
  const form = useAppForm({
    defaultValues: { code: '' },
    validators: { onSubmit: TOTPCodeSchema, onChange: TOTPCodeSchema },
    onSubmit: async ({ value }) => {
      try {
        // The answer is a fresh session; verifyTOTP keeps its tokens.
        await verifyTOTP({ code: value.code.trim() })
        await refreshSecurity()
        toast.success('Two-factor sign-in is on')
        onClose()
      } catch (error) {
        toast.error(error instanceof Error ? error.message : 'An error occurred')
      }
    },
  })
  const code = useStore(form.store, (state) => state.values.code)
  const isSubmitting = useStore(form.store, (state) => state.isSubmitting)

  return (
    <div className="grid max-w-xl gap-6">
      <section className="grid gap-3">
        <h3 className="font-medium">1. Scan the code</h3>
        <p className="text-muted-foreground text-sm">
          Use an authenticator app such as Google Authenticator, 1Password or Authy.
        </p>
        {/* White behind the code in both themes: scanners need the contrast. */}
        <div className="w-fit rounded-md border bg-white p-3">
          <QRCodeSVG value={setup.totp_uri} size={176} title="Authenticator QR code" />
        </div>
        {secret && (
          <p className="text-sm">
            Can't scan it? Enter this key:{' '}
            <code className="bg-muted rounded-chip px-1.5 py-0.5 font-mono break-all">
              {secret}
            </code>
          </p>
        )}
      </section>
      <section className="grid gap-3">
        <h3 className="font-medium">2. Save the backup codes</h3>
        <p className="text-muted-foreground text-sm">
          Keep them somewhere safe. Each one signs you in once if you lose your phone; they are not
          shown again.
        </p>
        <BackupCodes codes={setup.backup_codes} />
      </section>
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault()
          if (code.trim()) void form.handleSubmit()
        }}
      >
        <h3 className="font-medium">3. Enter a code</h3>
        <form.Field
          name="code"
          children={(field) => (
            <Field>
              <FieldLabel htmlFor="totp-confirm">Code from the app</FieldLabel>
              <OTPCodeInput
                id="totp-confirm"
                size="sm"
                value={field.state.value}
                onChange={field.handleChange}
              />
            </Field>
          )}
        />
        <div className="flex gap-2">
          <form.AppForm>
            <form.SubmitButton
              label={isSubmitting ? 'Verifying...' : 'Turn on'}
              disabled={!code.trim()}
              className="h-9 px-4"
            />
          </form.AppForm>
          <Button type="button" variant="secondary" onClick={onClose} disabled={isSubmitting}>
            Cancel
          </Button>
        </div>
      </form>
    </div>
  )
}

/** Two-factor sign-in is on: replace the backup codes, or turn it off. */
function Enabled() {
  const [confirming, setConfirming] = React.useState<'codes' | 'disable' | null>(null)
  const [codes, setCodes] = React.useState<string[] | null>(null)
  const confirmError = useConfirmIdentityError()
  const regenerate = useMutation({
    mutationFn: async (password: string) =>
      (await services.auth.totpBackupCodes(password)).data.backup_codes,
  })
  const disable = useMutation({
    mutationFn: (password: string) => services.auth.totpDisable(password),
  })
  const form = useAppForm({
    defaultValues: { password: '' },
    onSubmit: async ({ value }) => {
      try {
        if (confirming === 'codes') {
          const next = await regenerate.mutateAsync(value.password)
          setConfirming(null)
          form.reset()
          setCodes(next)
          toast.success('New backup codes made; the old ones no longer work')
        } else {
          await disable.mutateAsync(value.password)
          setConfirming(null)
          form.reset()
          await refreshSecurity()
          toast.success('Two-factor sign-in is off')
        }
      } catch (error) {
        confirmError(error)
      }
    },
  })
  const close = () => {
    setConfirming(null)
    form.reset()
  }

  return (
    <div className="grid gap-3.5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <StatusDot status="synced" label="Enabled" className={cn(STATE, 'text-success-text')} />
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            className={cn(ACTION, 'bg-muted')}
            disabled={regenerate.isPending}
            onClick={() => setConfirming('codes')}
          >
            <KeyRound />
            New backup codes
          </Button>
          <Button
            variant="destructive"
            className={ACTION}
            disabled={disable.isPending}
            onClick={() => setConfirming('disable')}
          >
            Turn off
          </Button>
        </div>
      </div>
      <p className={HINT}>
        Signing in asks for a code from your authenticator app after the password, on every browser
        you don't mark as trusted.
      </p>
      {codes && <BackupCodes codes={codes} />}
      <SimpleAlertScrollableDialogForm
        open={confirming !== null}
        onOpenChange={(open) => !open && close()}
        onSubmit={(e) => {
          e.preventDefault()
          void form.handleSubmit()
        }}
        title={confirming === 'codes' ? 'Make new backup codes?' : 'Turn off two-factor sign-in?'}
        description={
          confirming === 'codes'
            ? 'The current backup codes stop working.'
            : 'Signing in will take only your password.'
        }
        confirmText={confirming === 'codes' ? 'Make new codes' : 'Turn off'}
        loading={regenerate.isPending || disable.isPending}
        size="md"
      >
        <form.Field
          name="password"
          children={(field) => (
            <ConfirmPasswordField
              value={field.state.value}
              onChange={field.handleChange}
              onBlur={field.handleBlur}
              autoFocus
            />
          )}
        />
      </SimpleAlertScrollableDialogForm>
    </div>
  )
}

/** Two-factor sign-in with an authenticator app (TOTP). */
export default function TOTPSettings() {
  const { data, isPending, isError, error } = useQuery(queries.profile.security())
  const [setup, setSetup] = React.useState<Models.TOTPSetup | null>(null)
  // Setup starts once the user confirms it's them (see ConfirmPasswordField).
  const [confirming, setConfirming] = React.useState(false)
  const confirmError = useConfirmIdentityError()
  const enable = useMutation({
    mutationFn: async (password: string) => (await services.auth.totpEnable(password)).data,
  })
  const form = useAppForm({
    defaultValues: { password: '' },
    onSubmit: async ({ value }) => {
      try {
        const next = await enable.mutateAsync(value.password)
        setSetup(next)
        setConfirming(false)
        form.reset()
      } catch (err) {
        confirmError(err)
      }
    },
  })
  const enabled = data?.totp_enabled

  const content = () => {
    if (isPending) {
      return (
        <div className="grid max-w-xl gap-4">
          <Skeleton className="h-5 w-3/4" />
          <Skeleton className="h-10 w-32" />
        </div>
      )
    }
    if (isError) return <p className="text-destructive text-sm">{axiosErrorMessage(error)}</p>
    if (enabled) return <Enabled />
    if (setup) return <Setup setup={setup} onClose={() => setSetup(null)} />
    return (
      <div className="grid gap-3.5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <StatusDot
            status="pending"
            label="Not enabled"
            className={cn(STATE, 'text-warning-text')}
          />
          <Button
            variant="outline"
            className={cn(ACTION, 'bg-muted')}
            onClick={() => setConfirming(true)}
            disabled={enable.isPending}
          >
            <ShieldCheck />
            Set up 2FA
          </Button>
        </div>
        <p className={HINT}>
          With it on, someone who learns your password still can't sign in without your phone.
        </p>
        <SimpleAlertScrollableDialogForm
          open={confirming}
          onOpenChange={(open) => {
            setConfirming(open)
            if (!open) form.reset()
          }}
          onSubmit={(e) => {
            e.preventDefault()
            void form.handleSubmit()
          }}
          title="Set up two-factor sign-in"
          description="Next you scan a code with your authenticator app."
          confirmText="Continue"
          loading={enable.isPending}
          size="md"
        >
          <form.Field
            name="password"
            children={(field) => (
              <ConfirmPasswordField
                value={field.state.value}
                onChange={field.handleChange}
                onBlur={field.handleBlur}
                autoFocus
              />
            )}
          />
        </SimpleAlertScrollableDialogForm>
      </div>
    )
  }

  return (
    <SettingsCard
      icon={ShieldCheck}
      tone="success"
      body="form"
      title="Two-factor authentication"
      description="A code from your phone on top of the password."
    >
      {content()}
    </SettingsCard>
  )
}
