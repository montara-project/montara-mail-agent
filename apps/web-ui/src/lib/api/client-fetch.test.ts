import { beforeEach, expect, test } from 'bun:test'

// A browser just big enough for token-storage's cookies.
const jar = new Map<string, string>()
Object.assign(globalThis, {
  window: { location: { protocol: 'http:', pathname: '/', assign() {} }, __ENV__: {} },
  localStorage: { getItem: () => null, removeItem() {} },
})
Object.defineProperty(globalThis, 'document', {
  value: {
    get cookie() {
      return [...jar].map(([k, v]) => `${k}=${v}`).join('; ')
    },
    set cookie(line: string) {
      const [pair] = line.split(';')
      const [name, value] = pair.split('=')
      if (/Max-Age=0\b/.test(line)) jar.delete(name)
      else jar.set(name, value)
    },
  },
})

const { api, refreshAccessToken } = await import('./client-fetch')
const storage = await import('../auth/token-storage')

beforeEach(() => jar.clear())

test('a refresh that finishes after sign-out does not sign the user back in', async () => {
  storage.setAuthTokens({ accessToken: 'old', refreshToken: 'r1' })
  api.defaults.adapter = async (config) => {
    // The user signs out while the refresh is on the wire.
    storage.clearAuthTokens()
    return {
      data: { access_token: 'new', refresh_token: 'r2' },
      status: 200,
      statusText: 'OK',
      headers: {},
      config,
    }
  }
  await expect(refreshAccessToken()).rejects.toThrow()
  expect(storage.getStoredAccessToken()).toBeNull()
  expect(storage.getStoredRefreshToken()).toBeNull()
})

test('a refresh stores the new tokens', async () => {
  storage.setAuthTokens({ accessToken: 'old', refreshToken: 'r1' })
  api.defaults.adapter = async (config) => ({
    data: { access_token: 'new', refresh_token: 'r2' },
    status: 200,
    statusText: 'OK',
    headers: {},
    config,
  })
  expect(await refreshAccessToken()).toBe('new')
  expect(storage.getStoredRefreshToken()).toBe('r2')
})
