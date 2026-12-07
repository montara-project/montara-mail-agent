import { z } from 'zod'

// Vite only inlines vars prefixed with VITE_ into the client build.
const parsed = z
  .object({
    VITE_API_URL: z.url().optional(),
    VITE_APP_NAME: z.string().optional(),
  })
  // An empty value means unset.
  .parse({
    VITE_API_URL: import.meta.env.VITE_API_URL || undefined,
    VITE_APP_NAME: import.meta.env.VITE_APP_NAME || undefined,
  })

// The server a browser uses, unless the Community Edition picks another (see
// server-url.ts). Empty means the hosted Montara API, or in development this
// origin so Vite proxies /v1, /health and /mcp to the local API.
export const env = {
  ...parsed,
  VITE_API_URL:
    parsed.VITE_API_URL ||
    (import.meta.env.DEV ? window.location.origin : 'https://api.montaramail.web.id'),
}
