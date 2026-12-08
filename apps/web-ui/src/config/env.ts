import { z } from 'zod'

const parsed = z
  .object({
    API_URL: z.url().optional(),
    VITE_APP_NAME: z.string().optional(),
  })
  // An empty value means unset.
  .parse({
    API_URL: window.__ENV__?.API_URL || import.meta.env.API_URL || undefined,
    VITE_APP_NAME: import.meta.env.VITE_APP_NAME || undefined,
  })

// The server a browser uses, unless the Community Edition picks another (see
// server-url.ts). Defaults to http://localhost:8080 in development and the
// hosted Montara API in production.
export const env = {
  ...parsed,
  API_URL:
    parsed.API_URL ||
    (import.meta.env.DEV ? 'http://localhost:8080' : 'https://api.montaramail.web.id'),
}
