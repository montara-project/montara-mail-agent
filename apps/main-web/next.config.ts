import type { NextConfig } from 'next'

// The one outside origin is the analytics script (app/layout.tsx); inline
// scripts stay allowed for the framework's hydration payloads.
const ANALYTICS = 'https://analytics.masb0ymas.com'
const CSP = [
  "default-src 'self'",
  `script-src 'self' 'unsafe-inline' ${ANALYTICS}`,
  // The dev server's hot reload talks over a websocket.
  `connect-src 'self' ${ANALYTICS}${process.env.NODE_ENV === 'production' ? '' : ' ws: wss:'}`,
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob:",
  "font-src 'self' data:",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join('; ')

const nextConfig: NextConfig = {
  async headers() {
    return [
      {
        source: '/:path*',
        headers: [
          { key: 'Strict-Transport-Security', value: 'max-age=31536000' },
          { key: 'X-Content-Type-Options', value: 'nosniff' },
          { key: 'X-Frame-Options', value: 'DENY' },
          { key: 'Referrer-Policy', value: 'strict-origin-when-cross-origin' },
          { key: 'Content-Security-Policy', value: CSP },
        ],
      },
    ]
  },
}

export default nextConfig
