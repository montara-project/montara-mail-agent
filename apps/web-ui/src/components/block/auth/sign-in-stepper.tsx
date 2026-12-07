import { Check } from 'lucide-react'

import type { AuthStep } from '@/components/block/auth/login-form'

import { SIGN_IN_STEPS } from '@/components/block/auth/sign-in-helpers'

function stepIndicator(done: boolean, active: boolean, number: string) {
  if (done) return <Check className="size-2 text-success" aria-hidden />
  if (active) return <span className="size-[0.3125rem] rounded-full bg-accent-ink" aria-hidden />
  return (
    <span className="font-mono text-[0.6875rem] font-semibold text-ink-faint" aria-hidden>
      {number}
    </span>
  )
}

/** The 1-2-3 chips above the sign-in card; the active step gets the violet chip. */
export function SignInStepper({ step }: { step: AuthStep }) {
  const view = step === 'server' ? 'identify' : step
  return (
    <nav aria-label="Sign-in progress">
      <ol className="flex items-center gap-2">
        {SIGN_IN_STEPS.map((item, index) => {
          const done = view === 'verify' && index === 0
          const active = (view === 'identify' && index === 0) || (view === 'verify' && index === 1)
          const itemClass = active
            ? 'inline-flex items-center gap-1.5 rounded-chip border border-accent-ink/40 bg-accent-tint px-[0.5625rem] py-1'
            : 'inline-flex items-center gap-1.5 rounded-chip border border-transparent px-[0.5625rem] py-1'
          const labelClass = active
            ? 'font-mono text-[0.6875rem] font-bold text-foreground'
            : 'font-mono text-[0.6875rem] font-semibold text-ink-3'

          return (
            <li key={item.label} aria-current={active ? 'step' : undefined} className={itemClass}>
              {stepIndicator(done, active, item.n)}
              <span className={labelClass}>
                {item.label}
                {done && <span className="sr-only"> (completed)</span>}
              </span>
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
