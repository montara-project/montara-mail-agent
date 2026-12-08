import axios, { type AxiosError, type InternalAxiosRequestConfig } from 'axios'

import type { RefreshData } from './models/user'

import {
  authEpoch,
  clearAuthTokens,
  getStoredAccessToken,
  getStoredRefreshToken,
  setAuthTokens,
} from '../auth/token-storage'
import { SERVER_URL } from './server-url'

/** Path the browser is sent to when the session cannot be recovered. */
const SIGN_IN_PATH = '/sign-in'

const AUTH_PATH = '/v1/auth'
const TIME_OUT = 5 * 60_000 // 5 minutes

/**
 * The one axios instance every service uses. The access token issued at
 * sign-in is kept by `token-storage.ts` and sent as a Bearer header, so the API
 * can live on any origin configured via `API_URL` (or the chosen server).
 */
export const api = axios.create({
  baseURL: SERVER_URL,
  timeout: TIME_OUT,
})

api.interceptors.request.use((config) => {
  const accessToken = getStoredAccessToken()
  if (accessToken) {
    config.headers.Authorization = `Bearer ${accessToken}`
  }
  return config
})

/** Trade the stored refresh token for a new token set and store it. */
async function refreshTokens() {
  const refreshToken = getStoredRefreshToken()
  if (!refreshToken) {
    throw new Error('No refresh token')
  }

  const epoch = authEpoch()
  const res = await api.post<RefreshData>(`${AUTH_PATH}/token/refresh`, {
    refresh_token: refreshToken,
  })
  // Signed out while the refresh was in flight: drop the new tokens.
  if (authEpoch() !== epoch) {
    throw new Error('Signed out during refresh')
  }

  setAuthTokens({
    accessToken: res.data.access_token,
    refreshToken: res.data.refresh_token,
  })
}

type RetriableConfig = InternalAxiosRequestConfig & { _retried?: boolean }

// One refresh at a time: requests that fail together wait on the same call.
let refreshing: Promise<string> | null = null

/** Trade the stored refresh token for a fresh access token, sharing one in-flight request. */
export async function refreshAccessToken(): Promise<string> {
  refreshing ??= refreshTokens()
    .then(() => {
      const token = getStoredAccessToken()
      if (!token) throw new Error('No access token after refresh')
      return token
    })
    .finally(() => {
      refreshing = null
    })
  return refreshing
}

api.interceptors.response.use(undefined, async (error: AxiosError) => {
  if (error.code === 'ERR_NETWORK') {
    throw new Error('Network error')
  }

  const config = error.config as RetriableConfig | undefined
  const url = config?.url ?? ''
  const recoverable =
    error.response?.status === 401 &&
    config !== undefined &&
    !url.startsWith(`${AUTH_PATH}/email-password/sign-in`) &&
    !url.startsWith(`${AUTH_PATH}/passkey/sign-in`) &&
    url !== `${AUTH_PATH}/token` &&
    !url.startsWith(`${AUTH_PATH}/token/refresh`) &&
    // Signing out with an expired token must not refresh it back to life.
    !url.startsWith(`${AUTH_PATH}/sign-out`) &&
    // A wrong two-factor code answers 401 too; it must not sign anyone out.
    !url.startsWith(`${AUTH_PATH}/totp/verify`)

  if (!recoverable) {
    return Promise.reject(error)
  }

  // The access token expired: trade the refresh token for a new one, then
  // replay the request once.
  if (!config._retried && getStoredRefreshToken()) {
    config._retried = true

    try {
      await refreshAccessToken()
      return await api(config)
    } catch (retryError) {
      if ((retryError as AxiosError).response?.status !== 401) {
        return Promise.reject(retryError)
      }
    }
  }

  // The session is gone for good; the axios error is kept so callers can
  // still read the API envelope.
  clearAuthTokens()
  if (window.location.pathname !== SIGN_IN_PATH) {
    window.location.assign(SIGN_IN_PATH)
  }
  return Promise.reject(error)
})
