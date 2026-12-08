import type { SignInDto } from '../dtos/auth/schema'
import type { AuthResources } from './types/auth'

import { api } from '../client-fetch'

const path = '/v1/auth'

// The two-factor step goes by the pending cookie the sign-in (or enable)
// sets, so those calls carry cookies even when the API is on another origin.
const withCookies = { withCredentials: true }

const resources = (): AuthResources => ({
  signIn: (body: SignInDto) => api.post(`${path}/email-password/sign-in`, body, withCookies),
  me: () => api.get(`${path}/me`),
  signOut: () => api.post(`${path}/sign-out`, null, withCookies),
  totpEnable: (password) => api.post(`${path}/totp/enable`, { password }, withCookies),
  totpDisable: (password) => api.post(`${path}/totp/disable`, { password }, withCookies),
  totpBackupCodes: (password) =>
    api.post(`${path}/totp/generate-backup-codes`, { password }, withCookies),
  totpVerify: (body, backup) =>
    api.post(`${path}/totp/${backup ? 'verify-backup-code' : 'verify'}`, body, withCookies),
  oauthAuthorize: (provider, redirectTo) =>
    api.get(`${path}/oauth2/authorize/${provider}`, {
      ...withCookies,
      params: { redirect_to: redirectTo },
    }),
  oauthProviders: () => api.get('/v1/oauth-providers'),
  // The session cookie the OAuth callback set lives on the API's origin; the
  // same-origin (and dev-proxied) browser sends it on its own.
  passkeyOptions: () => api.post(`${path}/passkey/options`, {}, withCookies),
  passkeySignIn: (credential) => api.post(`${path}/passkey/sign-in`, credential, withCookies),
  exchangeSessionTokens: () => api.post(`${path}/token`, null, withCookies),
})

export const authServices = resources()
