import { cn } from '@montara-mail/shared/lib/utils'
import { Check, Mail } from 'lucide-react'

import type { AuthStep } from '@/components/block/auth/login-form'

import { EDITION_LABEL, leftPitch } from '@/components/block/auth/sign-in-helpers'

/** Left split-pane product pitch for the sign-in screen (desktop only). */
export function SignInAside({ step }: { step: AuthStep }) {
  const view = step === 'server' ? 'identify' : step
  const pitch = leftPitch(view)

  return (
    <aside className="relative hidden w-[35rem] shrink-0 flex-col justify-between overflow-hidden border-r border-border bg-gradient-to-b from-card to-background px-11 pt-11 pb-10 lg:flex">
      <div
        className="absolute -top-40 -left-44 size-[35rem] rounded-full bg-[radial-gradient(closest-side,color-mix(in_srgb,var(--accent-ink)_18%,transparent),transparent)]"
        aria-hidden
      />
      <div className="relative flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <div className="grid size-[1.875rem] place-items-center rounded-[0.5625rem] border border-accent-ink/25 bg-accent-tint">
            <Mail className="size-[0.9375rem] text-accent-soft" aria-hidden />
          </div>
          <span className="text-[0.875rem] font-bold">Montara Mail</span>
        </div>
        <span className="font-mono text-[0.6875rem] font-semibold text-ink-faint">
          {EDITION_LABEL}
        </span>
      </div>

      <div className="relative flex flex-col gap-3">
        <div className="flex items-center gap-[0.4375rem]">
          <span className="font-mono text-[0.6875rem] font-semibold text-accent-soft">
            {pitch.eyebrow}
          </span>
          <span className="size-[0.1875rem] rounded-full bg-ink-faint" aria-hidden />
          <span className="font-mono text-[0.6875rem] font-semibold text-ink-faint">
            {pitch.kicker}
          </span>
        </div>
        <p className="text-[2.125rem] font-bold leading-[1.15] text-foreground">{pitch.headline}</p>
        <p className="text-[0.875rem] leading-[1.6] text-ink-3">{pitch.sub}</p>
        {view === 'verify' ? (
          <div className="mt-2 flex flex-col gap-2.5 border-t border-border pt-[1.125rem]">
            {pitch.assurance.map((line) => (
              <div key={line} className="flex items-center gap-2">
                <Check className="size-3 shrink-0 text-accent-soft" aria-hidden />
                <p className="text-[0.78125rem] text-ink-3">{line}</p>
              </div>
            ))}
          </div>
        ) : (
          <div className="flex flex-wrap gap-1.5">
            {pitch.providers.map((provider) => (
              <span
                key={provider.label}
                className="inline-flex items-center gap-1.5 rounded-full bg-muted px-2.5 py-1 text-[0.71875rem] font-semibold text-muted-foreground"
              >
                <span className={cn('size-1.5 rounded-full', provider.dot)} aria-hidden />
                {provider.label}
              </span>
            ))}
          </div>
        )}
      </div>

      {view === 'verify' ? (
        <p className="relative font-mono text-[0.6875rem] text-ink-faint">
          Montara Mail · {EDITION_LABEL} inbox
        </p>
      ) : (
        <div className="relative flex justify-between border-t border-border pt-4">
          {pitch.trust.map((line) => (
            <div key={line} className="flex items-center gap-1.5">
              <Check className="size-[0.6875rem] shrink-0 text-accent-soft" aria-hidden />
              <span className="font-mono text-[0.6875rem] font-semibold text-ink-faint">
                {line}
              </span>
            </div>
          ))}
        </div>
      )}
    </aside>
  )
}
