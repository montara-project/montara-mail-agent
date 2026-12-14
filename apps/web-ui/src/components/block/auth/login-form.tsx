import { useAppForm } from '@montara-mail/shared/hooks'
import { cn } from '@montara-mail/shared/lib/utils'
import { Button } from '@montara-mail/shared/ui/button'
import { Checkbox } from '@montara-mail/shared/ui/checkbox'
import { Field, FieldLabel } from '@montara-mail/shared/ui/field'
import { Input } from '@montara-mail/shared/ui/input'
import { OTPCodeInput } from '@montara-mail/shared/ui/input-otp'
import { Separator } from '@montara-mail/shared/ui/separator'
import { useStore } from '@tanstack/react-form'
import { useQuery } from '@tanstack/react-query'
import { useRouter } from '@tanstack/react-router'
import {
  ArrowLeft,
  ArrowRight,
  Clock3,
  Fingerprint,
  KeyRound,
  Lock,
  Mail,
  Shield,
  Sparkles,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { toast } from 'sonner'

import googleLogo from '@/assets/brands/google-gradient.svg'
import outlookLogo from '@/assets/brands/outlook.svg'
import { ServerURLForm } from '@/components/block/settings/server-url-form'
import { SignInSchema, TOTPVerifySchema } from '@/lib/api/dtos/auth/schema'
import { queries } from '@/lib/api/queries'
import { SERVER_URL } from '@/lib/api/server-url'
import { signInWithEmail, verifyTOTP } from '@/lib/auth/email-auth'
import { type OAuthProvider, startOAuthSignIn } from '@/lib/auth/oauth-sign-in'
import { passkeyCancelled, passkeysSupported, signInWithPasskey } from '@/lib/auth/passkey'
import { COMMUNITY } from '@/lib/constants/edition'

/** The provider buttons above the email form, in order. */
const OAUTH_BUTTONS: { provider: OAuthProvider; label: string; logo: string }[] = [
  { provider: 'google', label: 'Google', logo: googleLogo },
  { provider: 'microsoft', label: 'Outlook', logo: outlookLogo },
]

/** The email last signed in with on this browser, offered again on the card. */
const LAST_EMAIL_KEY = 'auth.lastEmail'

/**
 * The provider dot for a chip: the mailbox domain's brand color, so the chip
 * reads like the account rows elsewhere in the app.
 */
function providerDotClass(email: string) {
  const domain = email.split('@')[1]?.toLowerCase() ?? ''
  if (/^(gmail|googlemail)\.com$/.test(domain)) return 'bg-brand-gmail'
  if (/(outlook|hotmail|live|msn)\./.test(domain)) return 'bg-brand-outlook'
  if (/^(proton\.(me|mail\.com))$/.test(domain)) return 'bg-brand-proton'
  if (/yahoo\./.test(domain)) return 'bg-brand-yahoo'
  if (/(icloud|me|mac)\.com$/.test(domain)) return 'bg-brand-icloud'
  return 'bg-ink-faint'
}

/**
 * The card's compact field style over the shared form fields: the design's
 * small label, a 42px field and a 14px faint leading icon.
 */
const AUTH_FIELDS = cn(
  'flex flex-col gap-3.5',
  '[&_[data-slot=field]]:gap-1.5',
  '[&_[data-slot=field-label]]:text-[0.78125rem] [&_[data-slot=field-label]]:font-semibold [&_[data-slot=field-label]]:text-muted-foreground',
  '[&_[data-slot=input-wrapper]]:h-[2.625rem] [&_[data-slot=input-wrapper]]:gap-[0.5625rem] [&_[data-slot=input-wrapper]]:px-3',
  // Important: InputWrapper's own icon size has the same specificity.
  '[&_[data-slot=input-wrapper]_svg]:size-3.5! [&_[data-slot=input-wrapper]>svg]:text-ink-faint',
  '[&_input]:text-[0.875rem]'
)

/**
 * The second step for a user with two-factor sign-in: a rotating code from
 * the authenticator app, or one of the backup codes.
 */
function TOTPStep({
  onDone,
  onBack,
  backup,
}: {
  onDone: () => Promise<void>
  onBack: () => void
  backup: boolean
}) {
  const form = useAppForm({
    defaultValues: { code: '', trust: false },
    validators: { onSubmit: TOTPVerifySchema, onChange: TOTPVerifySchema },
    onSubmit: async ({ value }) => {
      try {
        await verifyTOTP({ code: value.code.trim(), trust_device: value.trust }, backup)
        await onDone()
      } catch (error) {
        toast.error(error instanceof Error ? error.message : 'An error occurred')
      }
    },
  })
  const code = useStore(form.store, (state) => state.values.code)
  const isSubmitting = useStore(form.store, (state) => state.isSubmitting)

  return (
    <form
      className="flex flex-col gap-3.5"
      onSubmit={(e) => {
        e.preventDefault()
        if (code.trim()) void form.handleSubmit()
      }}
    >
      {/* The design's autofill banner. App codes can't be fetched from an
          inbox, so it stays a paste hint: OTPCodeInput splits a pasted code. */}
      {!backup && (
        <div className="flex items-center gap-2 rounded-md border border-accent-ink/40 bg-accent-tint px-[0.6875rem] py-[0.5625rem]">
          <Sparkles className="size-3 shrink-0 text-accent-soft" aria-hidden />
          <p className="text-[0.78125rem] text-accent-soft">
            Paste the code, and Montara fills each digit for you.
          </p>
        </div>
      )}
      <form.Field
        name="code"
        children={(field) => (
          <Field className="gap-1.5">
            {/* The visible label is the card head's title; this stays for screen readers. */}
            <FieldLabel htmlFor="totp-code" className="sr-only">
              {backup ? 'Backup code' : 'Authentication code'}
            </FieldLabel>
            {backup ? (
              <Input
                id="totp-code"
                variant="lg"
                value={field.state.value}
                onBlur={field.handleBlur}
                onChange={(e) => field.handleChange(e.target.value)}
                autoFocus
                autoComplete="one-time-code"
                maxLength={32}
                placeholder="One of your saved backup codes"
              />
            ) : (
              <OTPCodeInput
                id="totp-code"
                value={field.state.value}
                onChange={field.handleChange}
                autoFocus
              />
            )}
          </Field>
        )}
      />
      <form.AppForm>
        <form.SubmitButton
          label={isSubmitting ? 'Verifying…' : 'Verify and continue'}
          icon={ArrowRight}
          disabled={!code.trim()}
          className="h-11 w-full flex-row-reverse text-[0.875rem] font-bold [&_svg]:size-3.5"
        />
      </form.AppForm>
      <form.Field
        name="trust"
        children={(field) => (
          <div className="flex items-center gap-2">
            <Checkbox
              id="totp-trust"
              checked={field.state.value}
              onCheckedChange={(v) => field.handleChange(v === true)}
            />
            <label htmlFor="totp-trust" className="cursor-pointer py-1 text-[0.75rem] text-ink-3">
              Trust this browser for 30 days
            </label>
          </div>
        )}
      />
      <Button
        type="button"
        variant="ghost"
        className="h-10 w-full text-[0.8125rem] font-semibold text-muted-foreground"
        onClick={onBack}
      >
        <ArrowLeft className="size-3.5" />
        Back to sign-in
      </Button>
    </form>
  )
}

/** The line under the title for each screen of the login card. */
const STEP_DESCRIPTIONS = {
  server: 'Choose your Montara server',
  password:
    'One inbox for every mailbox you own. Sign in with email, Google, Outlook, a passkey, or a two-factor code.',
}

/** Which screen the login card shows; picking a server wins over the code step. */
function loginStep(
  pickServer: boolean,
  needsCode: boolean
): keyof typeof STEP_DESCRIPTIONS | 'code' {
  if (pickServer) return 'server'
  if (needsCode) return 'code'
  return 'password'
}

const AUTH_STEP_BY_SCREEN: Record<keyof typeof STEP_DESCRIPTIONS | 'code', AuthStep> = {
  password: 'identify',
  code: 'verify',
  server: 'server',
}

export type AuthStep = 'identify' | 'verify' | 'server'

export default function LoginForm({
  className,
  codeFirst = false,
  onStepChange,
  ...props
}: React.ComponentProps<'div'> & {
  /** Start at the code step: Google or Microsoft already vouched for the user. */
  codeFirst?: boolean
  /** The split page chrome (left panel, stepper) follows the card's step. */
  onStepChange?: (step: AuthStep) => void
}) {
  const router = useRouter()
  // Set once the password was right but the account asks for a code too.
  const [needsCode, setNeedsCode] = useState(codeFirst)
  // Choosing a server here, since an account on a self-hosted one can't reach settings first.
  const [pickServer, setPickServer] = useState(false)
  // Stays set on success: the browser leaves for the provider's consent screen.
  const [redirecting, setRedirecting] = useState<OAuthProvider | null>(null)
  // The email form's password field: hidden until "Continue with email" is used.
  const [showPassword, setShowPassword] = useState(false)
  // The verify step alternates between the app code and a backup code.
  const [backup, setBackup] = useState(false)
  // The email this browser last signed in with, offered as a chip on the card.
  const [lastEmail] = useState(() => {
    try {
      return localStorage.getItem(LAST_EMAIL_KEY) ?? ''
    } catch {
      return ''
    }
  })
  const changeServer = useRef<HTMLButtonElement>(null)
  // Only the providers the server has a client for; none until it answers.
  const {
    data: oauthProviders,
    isError: oauthFailed,
    refetch: refetchOAuth,
  } = useQuery(queries.auth.oauthProviders())
  const oauthButtons = OAUTH_BUTTONS.filter((b) => oauthProviders?.sign_in.includes(b.provider))
  const hasOidc = Boolean(oauthProviders?.sign_in.includes('oidc'))
  const oidcName = oauthProviders?.oidc_name || 'SSO'
  const passwordAvailable = oauthProviders?.email_password !== false
  const canPasskey = passkeysSupported()

  const enter = async () => {
    const email = form.state.values.email.trim()
    if (email) {
      try {
        localStorage.setItem(LAST_EMAIL_KEY, email)
      } catch {
        // Private mode; the chip is a convenience, not a requirement.
      }
    }
    await router.invalidate()
    await router.navigate({ to: '/dashboard' })
  }

  // A passkey verifies the user on the device, so it skips the code step.
  const [passkeyPending, setPasskeyPending] = useState(false)
  const signInWithKey = async () => {
    setPasskeyPending(true)
    try {
      await signInWithPasskey()
      await enter()
    } catch (error) {
      if (!passkeyCancelled(error)) {
        toast.error(error instanceof Error ? error.message : 'An error occurred')
      }
    } finally {
      setPasskeyPending(false)
    }
  }

  const signInWith = async (provider: OAuthProvider, label?: string) => {
    setRedirecting(provider)
    try {
      const authUrl = await startOAuthSignIn(provider, label)
      window.location.assign(authUrl)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'An error occurred')
      setRedirecting(null)
    }
  }

  const form = useAppForm({
    defaultValues: {
      email: '',
      password: '',
    },
    validators: {
      onSubmit: SignInSchema,
      onChange: SignInSchema,
    },
    onSubmit: async ({ value }) => {
      try {
        const res = await signInWithEmail(value)
        if (res && 'totp_redirect' in res) {
          setNeedsCode(true)
          return
        }
        await enter()
      } catch (error) {
        toast.error(error instanceof Error ? error.message : 'An error occurred')
      }
    },
  })
  const step = loginStep(pickServer, needsCode)

  useEffect(() => {
    onStepChange?.(AUTH_STEP_BY_SCREEN[step])
  }, [step, onStepChange])

  return (
    <div
      className={cn(
        'flex flex-col overflow-hidden rounded-2xl border border-border bg-card',
        'w-full',
        step === 'code' ? 'max-w-[28.75rem]' : 'max-w-[27.5rem]',
        className
      )}
      {...props}
    >
      {step === 'code' ? (
        <div className="flex flex-col gap-2.5 px-8 pt-[1.875rem] pb-[1.375rem]">
          <div className="flex items-center justify-between">
            <span className="font-mono text-[0.6875rem] font-semibold text-accent-soft">
              VERIFICATION
            </span>
            {/* Only an app code rotates; a backup code works once, whenever. */}
            {!backup && (
              <span className="inline-flex items-center gap-1 rounded-chip bg-warning/10 px-2 py-[0.1875rem]">
                <Clock3 className="size-2.5 text-warning-ink" aria-hidden />
                <span className="font-mono text-[0.6875rem] font-semibold text-warning-ink">
                  Rotates every 30 s
                </span>
              </span>
            )}
          </div>
          <h1 className="text-[1.6875rem] font-bold tracking-[-0.025rem]">
            {backup ? 'Enter a backup code' : 'Enter your 6-digit code'}
          </h1>
          <p className="flex flex-wrap items-center gap-2 text-[0.84375rem]">
            <span className="text-ink-3">Code from</span>
            <span className="font-bold text-ink-strong">
              {backup ? 'Backup code' : 'your authenticator app'}
            </span>
            <button
              type="button"
              onClick={() => setBackup(!backup)}
              className="-my-1 cursor-pointer rounded-xs py-1 font-semibold text-accent-soft underline-offset-2 hover:underline focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
            >
              {backup ? 'Use the app code' : 'Use a backup code'}
            </button>
          </p>
        </div>
      ) : (
        <div className="flex flex-col gap-2 px-[1.625rem] pt-[1.625rem] pb-[1.125rem]">
          <span className="font-mono text-[0.6875rem] font-semibold text-accent-soft">
            WELCOME BACK
          </span>
          <h1 className="text-[1.625rem] font-bold tracking-[-0.025rem]">Sign in to your inbox</h1>
          <p className="text-[0.84375rem] leading-[1.5] text-ink-3">{STEP_DESCRIPTIONS[step]}</p>
        </div>
      )}
      <div
        className={cn(
          'flex flex-col gap-3.5 px-[1.625rem] pb-[1.375rem]',
          step === 'code' && 'px-8 pb-6'
        )}
      >
        {step === 'server' && (
          <ServerURLForm
            autoFocus
            onCancel={() => {
              flushSync(() => setPickServer(false))
              changeServer.current?.focus()
            }}
          />
        )}
        {step === 'password' && (
          <>
            {oauthButtons.length > 0 && (
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                {oauthButtons.map(({ provider, label, logo }) => (
                  <Button
                    key={provider}
                    type="button"
                    variant="secondary"
                    className="h-11 w-full gap-2 rounded-control border border-border bg-muted text-[0.84375rem] font-semibold shadow-none"
                    disabled={redirecting !== null || passkeyPending}
                    onClick={() => void signInWith(provider)}
                  >
                    <img src={logo} alt="" width={16} height={16} className="size-4" />
                    {redirecting === provider ? 'Redirecting…' : label}
                  </Button>
                ))}
              </div>
            )}
            {oauthButtons.length > 0 && (canPasskey || hasOidc) && <Separator />}
            {canPasskey && (
              <Button
                type="button"
                variant="secondary"
                className="h-11 w-full gap-2 rounded-control border border-border bg-muted text-[0.84375rem] font-semibold shadow-none"
                disabled={redirecting !== null || passkeyPending}
                onClick={() => void signInWithKey()}
              >
                <Fingerprint className="size-4" aria-hidden />
                {passkeyPending ? 'Waiting for your passkey…' : 'Sign in with a passkey'}
              </Button>
            )}
            {hasOidc && (
              <Button
                type="button"
                variant={passwordAvailable ? 'secondary' : 'primary'}
                className={cn(
                  'h-11 w-full gap-2 rounded-control',
                  passwordAvailable
                    ? 'border border-border bg-muted text-[0.84375rem] font-semibold shadow-none'
                    : 'text-[0.875rem] font-bold'
                )}
                disabled={redirecting !== null || passkeyPending}
                onClick={() => void signInWith('oidc', oidcName)}
              >
                <KeyRound className="size-4" aria-hidden />
                {redirecting === 'oidc' ? 'Redirecting…' : `Continue with ${oidcName}`}
              </Button>
            )}
            {oauthFailed && (
              <p className="text-[0.75rem] text-ink-3">
                Couldn't load sign-in providers.{' '}
                <button
                  type="button"
                  className="-my-1 cursor-pointer rounded-xs py-1 font-semibold text-foreground underline underline-offset-2 focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
                  onClick={() => void refetchOAuth()}
                >
                  Try again
                </button>
              </p>
            )}
            {passwordAvailable &&
              (hasOidc || oauthButtons.length > 0 || oauthFailed || canPasskey) && (
                <div className="flex items-center gap-2.5" aria-hidden>
                  <span className="h-px grow bg-border" />
                  <span className="font-mono text-[0.6875rem] font-semibold text-ink-faint">
                    or
                  </span>
                  <span className="h-px grow bg-border" />
                </div>
              )}
            {!passwordAvailable && !hasOidc && oauthButtons.length === 0 && !canPasskey && (
              <p className="text-[0.78125rem] text-muted-foreground">
                No sign-in method is currently available on this server. Check your OIDC
                configuration.
              </p>
            )}
            {passwordAvailable && (
              <form
                className={AUTH_FIELDS}
                noValidate
                onSubmit={(e) => {
                  e.preventDefault()
                  // "Continue with email" reveals the password; the next press signs in.
                  if (!showPassword) {
                    flushSync(() => setShowPassword(true))
                    document.getElementById('password')?.focus()
                  } else {
                    form.handleSubmit()
                  }
                }}
              >
                <form.AppField
                  name="email"
                  children={(field) => (
                    <field.TextField
                      label="Email address"
                      icon={Mail}
                      type="email"
                      autoComplete="username"
                      placeholder="hello@montaramail.web.id"
                    />
                  )}
                />
                {showPassword && (
                  <div className="animate-[fade-up_180ms_ease-out] motion-reduce:animate-none">
                    <form.AppField
                      name="password"
                      children={(field) => (
                        <field.PasswordField label="Password" autoComplete="current-password" />
                      )}
                    />
                  </div>
                )}
                <form.AppForm>
                  {/* Reversed so the arrow trails the label, as in the design. */}
                  <form.SubmitButton
                    label={showPassword ? 'Sign in' : 'Continue with email'}
                    icon={showPassword ? undefined : ArrowRight}
                    className={cn(
                      'h-11 w-full rounded-control px-4 text-[0.875rem] font-bold [&_svg]:size-3.5',
                      !showPassword && 'flex-row-reverse'
                    )}
                  />
                </form.AppForm>
              </form>
            )}
            {passwordAvailable && lastEmail && (
              <div className="flex flex-col gap-[0.4375rem] border-t border-border pt-2">
                <span className="font-mono text-[0.6875rem] font-semibold text-ink-faint">
                  Recently used
                </span>
                <div className="flex flex-wrap gap-1.5">
                  <button
                    type="button"
                    onClick={() => {
                      form.setFieldValue('email', lastEmail)
                      document.getElementById('email')?.focus()
                    }}
                    className="inline-flex cursor-pointer items-center gap-1.5 rounded-full border border-border bg-muted px-3 py-1.5 text-[0.71875rem] font-semibold text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
                  >
                    <span className={cn('size-1.5 rounded-full', providerDotClass(lastEmail))} />
                    {lastEmail}
                  </button>
                </div>
              </div>
            )}
          </>
        )}
        {step === 'code' && (
          // The key remounts the step when the mode flips, so a code left from
          // the other mode can't fail verification.
          <TOTPStep
            key={backup ? 'backup' : 'app'}
            backup={backup}
            onDone={enter}
            onBack={() => {
              flushSync(() => setNeedsCode(false))
              document.getElementById('password')?.focus()
            }}
          />
        )}
      </div>
      {step === 'code' ? (
        <div className="flex items-center gap-2 border-t border-border bg-secondary/50 px-8 py-[0.8125rem]">
          <Shield className="size-[0.6875rem] shrink-0 text-ink-faint" aria-hidden />
          <p className="font-mono text-[0.6875rem] text-ink-faint">
            Codes are verified by your server and never stored.
          </p>
        </div>
      ) : (
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-secondary/50 px-[1.625rem] py-3">
          <div className="flex items-center gap-2">
            <Lock className="size-[0.6875rem] shrink-0 text-ink-faint" aria-hidden />
            <p className="font-mono text-[0.6875rem] text-ink-faint">
              Sent only to your server, encrypted in transit.
            </p>
          </div>
          {COMMUNITY && step !== 'server' && (
            <button
              ref={changeServer}
              type="button"
              onClick={() => setPickServer(true)}
              className="-my-1 cursor-pointer rounded-xs py-1 font-mono text-[0.6875rem] font-semibold text-foreground underline underline-offset-2 hover:text-accent-soft focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
              title={`Current server: ${SERVER_URL}`}
            >
              Change server
            </button>
          )}
        </div>
      )}
    </div>
  )
}
