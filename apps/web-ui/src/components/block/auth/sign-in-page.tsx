import { useQuery } from '@tanstack/react-query'
import { useRouter } from '@tanstack/react-router'
import { Loader2, Mail } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

import LoginForm, { type AuthStep } from '@/components/block/auth/login-form'
import { SignInAside } from '@/components/block/auth/sign-in-aside'
import {
  EDITION_LABEL,
  PRIVACY_URL,
  resolveProviderLabel,
  resolveSignInErrorMessage,
  TERMS_URL,
} from '@/components/block/auth/sign-in-helpers'
import { SignInStepper } from '@/components/block/auth/sign-in-stepper'
import { queries } from '@/lib/api/queries'
import { completeOAuthSignIn, isOAuthProvider } from '@/lib/auth/oauth-sign-in'
import { COMMUNITY } from '@/lib/constants/edition'

export type SignInSearch = {
  via?: string
  totp?: number
  error?: string
}

export default function SignInPage({ via, totp, error }: SignInSearch) {
  const provider = isOAuthProvider(via) ? via : undefined
  const needsCode = provider !== undefined && totp === 1
  const router = useRouter()
  const { data: oauthProviders } = useQuery(queries.auth.oauthProviders())
  const providerLabel = resolveProviderLabel(provider, oauthProviders?.oidc_name)
  const [exchanging, setExchanging] = useState(false)
  const [authStep, setAuthStep] = useState<AuthStep>('identify')
  const attempted = useRef(false)

  useEffect(() => {
    if (error && !attempted.current) {
      attempted.current = true
      toast.error(resolveSignInErrorMessage(error, providerLabel))
      return
    }
    if (!provider || needsCode || attempted.current) return
    attempted.current = true
    setExchanging(true)

    completeOAuthSignIn()
      .then(async () => {
        await router.invalidate()
        await router.navigate({ to: '/dashboard', replace: true })
      })
      .catch(() => {
        toast.error(`${providerLabel} sign-in didn't finish. Try again, or log in with your email.`)
      })
      .finally(() => setExchanging(false))
  }, [error, provider, providerLabel, needsCode, router])

  const recoveryHint = COMMUNITY
    ? 'Lost access? Reset your account from the Montara server CLI.'
    : 'Lost access? Contact support or your organization admin for help.'

  return (
    <main className="flex min-h-svh bg-background">
      <SignInAside step={authStep} />

      <section className="relative flex min-w-0 flex-1 flex-col items-center justify-center px-4 py-10 sm:px-10 lg:px-[3.75rem]">
        {exchanging ? (
          <div role="status" className="flex flex-col items-center gap-3 text-center">
            <Loader2
              className="text-muted-foreground size-6 animate-spin motion-reduce:animate-none"
              aria-hidden
            />
            <p className="text-muted-foreground text-sm">Finishing {providerLabel} sign-in…</p>
          </div>
        ) : (
          <div className="flex w-full flex-col items-center gap-[1.125rem]">
            <div className="flex items-center gap-2.5 lg:hidden">
              <div className="grid size-[1.875rem] place-items-center rounded-[0.5625rem] border border-accent-ink/25 bg-accent-tint">
                <Mail className="size-[0.9375rem] text-accent-soft" aria-hidden />
              </div>
              <span className="text-[0.875rem] font-bold">Montara Mail</span>
              <span className="font-mono text-[0.6875rem] font-semibold text-ink-faint">
                · {EDITION_LABEL}
              </span>
            </div>
            <SignInStepper step={authStep} />
            <LoginForm codeFirst={needsCode} onStepChange={setAuthStep} />
            <div className="flex flex-col items-center gap-1 text-center">
              <p className="text-[0.75rem] text-ink-faint">
                By continuing you agree to the{' '}
                <a
                  href={TERMS_URL}
                  target="_blank"
                  rel="noreferrer"
                  className="rounded-xs underline underline-offset-2 hover:text-muted-foreground focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
                >
                  Terms
                  <span className="sr-only"> (opens in a new tab)</span>
                </a>{' '}
                and the{' '}
                <a
                  href={PRIVACY_URL}
                  target="_blank"
                  rel="noreferrer"
                  className="rounded-xs underline underline-offset-2 hover:text-muted-foreground focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
                >
                  Privacy Policy
                  <span className="sr-only"> (opens in a new tab)</span>
                </a>
                .
              </p>
              <p className="text-[0.75rem] text-ink-faint">{recoveryHint}</p>
            </div>
          </div>
        )}
      </section>
    </main>
  )
}
