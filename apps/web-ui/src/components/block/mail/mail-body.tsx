import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useTheme } from 'next-themes'
import React from 'react'

// No scripts, no forms, nothing loaded but images, styles and fonts; links
// open in a new tab. allow-same-origin only lets this page read the frame's
// height: without allow-scripts the email can't use it. http: images stay
// allowed — old newsletters embed them — but the frame's policy is the
// intersection with the API's, which already limits what inherits.
const SANDBOX = 'allow-same-origin allow-popups allow-popups-to-escape-sandbox'
export const CSP =
  "default-src 'none'; img-src https: http: data:; style-src 'unsafe-inline' https:; font-src https: data:"

// An email that styles its own dark mode says so in its CSS or meta tags.
const OWN_DARK_MODE = /prefers-color-scheme\s*:\s*dark|color-scheme[^;>]*dark/i
// Inverts lightness but keeps hues; applied twice (page, then images) it cancels out.
const INVERT = 'filter: invert(1) hue-rotate(180deg);'

/**
 * Every image loads lazily: the frame is as tall as the email, so the browser
 * measures each image against the app's viewport and fetches it when it nears
 * the screen, and the frame's load no longer waits for all of them. The
 * attributes go first in the tag; a parser keeps the first of a duplicated
 * attribute, so they win over the email's own.
 */
const lazyImages = (html: string) =>
  html.replace(/<img\b/gi, '<img loading="lazy" decoding="async"')

/**
 * The frame's own styles. The page stays transparent so the app's card shows
 * through. In dark mode an email with its own dark styles gets to use them;
 * any other email is inverted, with images inverted back, so dark text on a
 * white layout turns light on dark instead of vanishing.
 */
function frameStyle(dark: boolean, ownDarkMode: boolean, rootPx: number) {
  const invert = dark && !ownDarkMode
  return `
    :root { color-scheme: ${ownDarkMode ? 'light dark' : 'light'}; }
    html { overflow: hidden; font-size: ${rootPx}px; ${invert ? INVERT : ''} }
    html, body { margin: 0; background: transparent; }
    body { padding: 1px 0; color: CanvasText; font: 0.875rem/1.5 system-ui, sans-serif; overflow-wrap: anywhere; overflow-x: auto; }
    /* The frame is sized from the body, so an email's body { height: 100% } would pin it to the frame. */
    :root > body { height: auto !important; min-height: 0 !important; }
    img { max-width: 100%; height: auto; }
    ${invert ? `img, picture, video, [background], [style*="background-image"] { ${INVERT} }` : ''}
  `
}

/**
 * An email's HTML, isolated in a sandboxed frame that grows with its content
 * (images loading late included), so the email's CSS can't leak into the app.
 * A skeleton stands in until the frame has loaded and been measured.
 */
function HtmlBody({ html }: { html: string }) {
  const ref = React.useRef<HTMLIFrameElement>(null)
  const [height, setHeight] = React.useState(240)
  // Per email: switching the theme reloads the frame in place, without the skeleton.
  const [loaded, setLoaded] = React.useState(false)
  const [seenHtml, setSeenHtml] = React.useState(html)
  if (html !== seenHtml) {
    setSeenHtml(html)
    setLoaded(false)
  }
  const dark = useTheme().resolvedTheme !== 'light'
  const ownDarkMode = OWN_DARK_MODE.test(html)
  // The frame's base font tracks the app's root size, so wide-display scaling
  // reaches the email too.
  const [rootPx, setRootPx] = React.useState(16)
  React.useEffect(() => {
    const update = () => setRootPx(parseFloat(getComputedStyle(document.documentElement).fontSize))
    update()
    window.addEventListener('resize', update)
    return () => window.removeEventListener('resize', update)
  }, [])

  // Our head goes first so the CSP and base apply before the email's own markup.
  const srcDoc = React.useMemo(
    () =>
      `<meta http-equiv="Content-Security-Policy" content="${CSP}"><base target="_blank"><style>${frameStyle(dark, ownDarkMode, rootPx)}</style>${lazyImages(html)}`,
    [html, dark, ownDarkMode, rootPx]
  )

  // The body's own box, not the document's: the document is never shorter
  // than the frame, so measuring it could only ever grow.
  const observerRef = React.useRef<ResizeObserver | null>(null)
  React.useEffect(() => () => observerRef.current?.disconnect(), [])

  const fit = React.useCallback(() => {
    observerRef.current?.disconnect()
    observerRef.current = null
    const body = ref.current?.contentDocument?.body
    if (!body) return
    const measure = () => setHeight(Math.ceil(body.getBoundingClientRect().height))
    measure()
    setLoaded(true)
    const observer = new ResizeObserver(measure)
    observer.observe(body)
    observerRef.current = observer
  }, [])

  return (
    <div className="relative" aria-busy={!loaded}>
      {/* In flow while loading, so the page below sits under the skeleton, not
          under the frame's guessed height; the hidden frame is laid over it. */}
      {!loaded && (
        <div className="grid max-w-3xl gap-3" aria-hidden>
          <Skeleton className="h-5 w-2/3" />
          <Skeleton className="h-4 w-full" />
          <Skeleton className="h-4 w-11/12" />
          <Skeleton className="h-40 w-full" />
          <Skeleton className="h-4 w-4/5" />
        </div>
      )}
      <iframe
        ref={ref}
        title="Email content"
        sandbox={SANDBOX}
        srcDoc={srcDoc}
        onLoad={fit}
        // Matching the frame's color scheme to its page keeps the browser from
        // painting an opaque backdrop behind the transparent page.
        style={{ height, colorScheme: ownDarkMode && dark ? 'dark' : 'light' }}
        className={`block w-full transition-opacity duration-200 motion-reduce:transition-none ${loaded ? '' : 'pointer-events-none absolute inset-x-0 top-0 opacity-0'}`}
      />
    </div>
  )
}

/** The mail's HTML when it has some, else its plain text. */
export default function MailBody({ html, text }: { html?: string | null; text?: string }) {
  if (html) return <HtmlBody html={html} />
  return <div className="max-w-3xl text-[1rem] leading-relaxed whitespace-pre-line">{text}</div>
}
