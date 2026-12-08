import type { ISO8601DateString } from '@montara-mail/shared/types/time'

/** Authula user, as returned inside GET /me and the sign-in body. */
export interface User {
  id: string
  name: string
  email: string
  email_verified: boolean
  image: string | null
  created_at: ISO8601DateString
  updated_at: ISO8601DateString
  /** Authula's free-form metadata; the app keeps the user's timezone and preferences here. */
  metadata?: {
    timezone?: string
    split_inbox?: boolean
    agent_panel?: 'beside' | 'floating'
  } | null
}

/** GET /v1/auth/me. Authula answers unwrapped, without the {data} envelope. */
export interface MeData {
  user: User
}

/** POST /v1/auth/email-password/sign-in, with the tokens the server adds. */
export interface SignInData extends MeData {
  access_token: string
  refresh_token: string
  expires_at: ISO8601DateString
  expires_in: number
}

/** POST /v1/auth/token/refresh. */
export interface RefreshData {
  access_token: string
  refresh_token: string
}

/**
 * POST /v1/auth/token: a token pair for the caller's session cookie, the
 * answer an OAuth sign-in trades for after the consent redirect. Authula adds
 * the same fields a sign-in body carries, minus the user.
 */
export interface TokenPairData {
  access_token: string
  refresh_token: string
  expires_at: ISO8601DateString
  expires_in: number
}

/** GET /v1/auth/oauth2/authorize/{google,microsoft,oidc}. Authula answers unwrapped. */
export interface OAuthAuthUrl {
  auth_url: string
}

/** GET /v1/oauth-providers: the providers whose OAuth client is configured. */
export interface OAuthProviders {
  /** "Login with" buttons. */
  sign_in: ('google' | 'microsoft' | 'oidc')[]
  /** Configured OIDC display name (e.g. "Pocket ID"). */
  oidc_name?: string
  /** False when OIDC_DISABLE_PASSWORD_LOGIN turns off password sign-in. */
  email_password?: boolean
  /** "Connect" buttons, by mailbox provider (gmail, outlook, yahoo, zoho). */
  mailbox: string[]
}

/**
 * A sign-in of a user with two-factor sign-in on: no tokens yet, only a
 * pending cookie for POST /totp/verify.
 */
export interface TOTPRedirect {
  totp_redirect: true
}

/** GET /v1/me/security. */
export interface UserSecurity {
  /** False for a user who only signs in with Google, Microsoft or a magic link. */
  has_password: boolean
  /** The account is linked to Google sign-in. */
  has_google: boolean
  /** The account is linked to Microsoft sign-in. */
  has_microsoft: boolean
  /** The account is linked to generic OIDC single sign-on. */
  has_oidc: boolean
  /** Display name of the linked OIDC provider when configured. */
  oidc_name?: string
  totp_enabled: boolean
  /** Sees the Platform pages, such as IP Block. */
  super_user: boolean
}

/** A place the user is signed in (GET /v1/me/sessions). */
export interface Session {
  id: string
  ip_address: string | null
  /** Raw User-Agent header; empty when the sign-in sent none. */
  user_agent: string | null
  created_at: ISO8601DateString
  /** Renewed at most once a day, so only roughly the last activity. */
  updated_at: ISO8601DateString
  expires_at: ISO8601DateString
  /** The session this browser signed in with. */
  current: boolean
}

/** A passkey the user signs in with (GET /v1/me/passkeys); never its key. */
export interface Passkey {
  id: string
  name: string
  created_at: ISO8601DateString
  last_used_at: ISO8601DateString | null
}

/** POST /v1/auth/totp/enable: on once a first code is verified. */
export interface TOTPSetup {
  totp_uri: string
  backup_codes: string[]
}
