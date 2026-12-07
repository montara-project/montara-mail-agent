import type { AuthStep } from '@/components/block/auth/login-form'

import { OAUTH_PROVIDER_NAMES, type OAuthProvider } from '@/lib/auth/oauth-sign-in'
import { COMMUNITY } from '@/lib/constants/edition'

export const TERMS_URL = 'https://www.montaramail.web.id/terms'
export const PRIVACY_URL = 'https://www.montaramail.web.id/privacy'

/** The edition label the design shows next to the brand and on the left foot. */
export const EDITION_LABEL = COMMUNITY ? 'self-hosted' : 'cloud'

/** The right panel's three steps; step 3 is the signed-in inbox, never a page here. */
export const SIGN_IN_STEPS = [
  { n: '1', label: 'Sign in' },
  { n: '2', label: 'Verify' },
  { n: '3', label: 'Inbox' },
] as const

export const SIGN_IN_PROVIDERS = [
  { label: 'Gmail', dot: 'bg-brand-gmail' },
  { label: 'Outlook', dot: 'bg-brand-outlook' },
  { label: 'Yahoo', dot: 'bg-brand-yahoo' },
  { label: 'iCloud', dot: 'bg-brand-icloud' },
  { label: '+ IMAP', dot: 'bg-ink-faint' },
] as const

export function resolveProviderLabel(provider?: OAuthProvider, oidcName?: string): string {
  if (!provider) return ''
  if (provider === 'oidc') return oidcName || OAUTH_PROVIDER_NAMES.oidc
  return OAUTH_PROVIDER_NAMES[provider]
}

export function resolveSignInErrorMessage(error: string, providerLabel: string): string {
  if (error === 'no-access') {
    return 'This account is not allowed to sign in with SSO.'
  }
  return `${providerLabel || 'SSO'} sign-in didn't finish. Try again.`
}

/** The left panel's story, per card step. Server picking reuses the identify story. */
export function leftPitch(step: AuthStep) {
  if (step === 'verify') {
    return {
      eyebrow: 'Sign-in flow',
      kicker: 'step 2 of 3',
      headline: 'Your authenticator app has the code.',
      sub: 'Enter the rotating code from your authenticator app, or one of your backup codes, to finish signing in.',
      providers: [] as typeof SIGN_IN_PROVIDERS | readonly [],
      assurance: [
        'Codes rotate every 30 seconds and are never stored',
        'One sign-in covers every mailbox you connect',
      ],
      trust: [] as string[],
    }
  }
  return {
    eyebrow: 'ONE SIGN IN',
    kicker: 'Gmail, Outlook & IMAP',
    headline: 'Every mailbox lands in the same inbox.',
    sub: 'Sign in once and Montara keeps Gmail, Outlook, and your IMAP accounts side by side: searchable, tagged, and ready for your drafts.',
    providers: SIGN_IN_PROVIDERS,
    assurance: [] as string[],
    trust: COMMUNITY
      ? ['self-hosted', 'encrypted at rest', 'two-factor ready']
      : ['encrypted at rest', 'two-factor ready', 'open api'],
  }
}
