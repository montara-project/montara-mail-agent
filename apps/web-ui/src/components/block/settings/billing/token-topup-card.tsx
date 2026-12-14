import { NumberInput } from '@montara-mail/shared/block/common/number-input'
import { useAppForm } from '@montara-mail/shared/hooks'
import { toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { formatRupiah } from '@montara-mail/shared/lib/string'
import { cn } from '@montara-mail/shared/lib/utils'
import { Button } from '@montara-mail/shared/ui/button'
import { Card } from '@montara-mail/shared/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@montara-mail/shared/ui/dialog'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useStore } from '@tanstack/react-form'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ExternalLink, QrCode, Sparkles, Tag, Wallet, Zap } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import { queries } from '@/lib/api/queries'

/** The design's rate: Rp1.000 per 1M tokens, a 10M floor in 1M steps. */
const IDR_PER_MILLION = 1_000
const MIN_MILLIONS = 10
/** The presets, in millions of tokens; the first is selected. */
const PRESETS = [10, 25, 50, 100] as const

/**
 * A count of millions, exact and grouped like the rupiah beside it: 1.234M.
 * formatTokens rounds past 999M (1,234M reads as 1.2B), which misstates what is bought.
 */
const millions = (n: number) => `${n.toLocaleString('id-ID')}M`

type Method = 'wallet' | 'gateway'

/**
 * How to pay for a purchase: the wallet, at once, when its balance covers the
 * total; or BorderPay's QRIS checkout, which credits the tokens once paid.
 * A gateway purchase ends on its checkout link.
 */
function PayDialog({
  tokens,
  total,
  open,
  onOpenChange,
  onPaid,
}: {
  /** In millions, as the card counts them. */
  tokens: number
  total: number
  open: boolean
  onOpenChange: (open: boolean) => void
  onPaid: () => void
}) {
  const walletQuery = useQuery(queries.billing.wallet())
  const buy = useMutation(queries.quota.createTopup())
  const balance = walletQuery.data?.balance_idr
  const covered = balance !== undefined && balance >= total
  const [checkout, setCheckout] = React.useState<string | null>(null)
  const payLink = React.useRef<HTMLAnchorElement>(null)

  const form = useAppForm({
    defaultValues: { method: 'wallet' as Method },
    onSubmit: async ({ value }) => {
      const selected: Method =
        value.method === 'wallet' && balance !== undefined && !covered ? 'gateway' : value.method
      try {
        const result = await buy.mutateAsync({ tokens: tokens * 1_000_000, method: selected })
        onPaid()
        if (result.pay_url) {
          setCheckout(result.pay_url)
          return
        }
        // The wallet, the balance and the ledger refetch through the mutation's invalidations.
        toast.success(`${millions(tokens)} tokens added to your balance`)
        close()
      } catch (error) {
        toastAxiosError(error)
      }
    },
  })

  const method = useStore(form.store, (state) => state.values.method)
  // A wallet that can't cover the total leaves the gateway as the only way.
  const chosen: Method =
    method === 'wallet' && balance !== undefined && !covered ? 'gateway' : method

  const close = () => {
    onOpenChange(false)
    setCheckout(null)
    form.reset()
  }

  const options: {
    value: Method
    icon: typeof Wallet
    title: string
    note: string
    disabled?: boolean
  }[] = [
    {
      value: 'wallet',
      icon: Wallet,
      title: 'Wallet balance',
      note:
        balance === undefined
          ? 'Loading the balance…'
          : covered
            ? `${formatRupiah(balance)} available · ${formatRupiah(balance - total)} left after`
            : `${formatRupiah(balance)} available · not enough, top up the wallet first`,
      disabled: !covered,
    },
    {
      value: 'gateway',
      icon: QrCode,
      title: 'QRIS via BorderPay',
      note: 'Scan to pay; the tokens land once the payment does.',
    },
  ]

  return (
    <Dialog open={open} onOpenChange={(next) => !next && close()}>
      <DialogContent className="gap-0 p-0 sm:max-w-md">
        {checkout ? (
          <>
            <div className="grid gap-4 p-6">
              <div className="grid gap-1.5 pe-8">
                <DialogTitle>Complete your purchase</DialogTitle>
                <DialogDescription>
                  Scan the QRIS or pay at the BorderPay checkout. The tokens land in your balance
                  once it is paid.
                </DialogDescription>
              </div>
            </div>
            <div className="flex flex-wrap justify-end gap-2 border-t p-4">
              <Button variant="outline" onClick={close}>
                Done
              </Button>
              <Button asChild>
                {/* autoFocus: Radix skips links when it picks the first focus. */}
                <a ref={payLink} href={checkout} target="_blank" rel="noreferrer" autoFocus>
                  <ExternalLink aria-hidden />
                  Open the payment page
                </a>
              </Button>
            </div>
          </>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault()
              void form.handleSubmit()
            }}
          >
            <div className="grid gap-4 p-6">
              <div className="grid gap-1.5 pe-8">
                <DialogTitle>{`Buy ${millions(tokens)} tokens`}</DialogTitle>
                <DialogDescription>
                  {`${formatRupiah(total)} at ${formatRupiah(IDR_PER_MILLION)} per 1M tokens. Choose how to pay.`}
                </DialogDescription>
              </div>
              <form.Field
                name="method"
                children={(field) => (
                  <div role="radiogroup" aria-label="Payment method" className="grid gap-2">
                    {options.map((option) => (
                      // The title inside names the radio; the rule can't see text that comes from a variable.
                      // oxlint-disable-next-line jsx-a11y/label-has-associated-control
                      <label
                        key={option.value}
                        className={cn(
                          'has-[:focus-visible]:ring-ring/50 flex items-start gap-3 rounded-[0.5625rem] border px-3 py-2.5 has-[:focus-visible]:ring-[0.1875rem]',
                          chosen === option.value
                            ? 'border-accent-ink/40 bg-accent-ink/6'
                            : 'border-border',
                          option.disabled
                            ? 'cursor-not-allowed opacity-60'
                            : 'hover:bg-accent/50 cursor-pointer'
                        )}
                      >
                        <input
                          type="radio"
                          name={field.name}
                          value={option.value}
                          checked={chosen === option.value}
                          disabled={option.disabled}
                          onChange={() => field.handleChange(option.value)}
                          className="accent-accent-ink mt-0.5 size-3.5 shrink-0"
                        />
                        <option.icon className="text-ink-3 mt-px size-4 shrink-0" aria-hidden />
                        <span className="grid min-w-0 gap-0.5">
                          <span className="text-[0.84375rem] leading-[1.0625rem] font-semibold">
                            {option.title}
                          </span>
                          <span className="text-ink-3 text-[0.75rem] leading-[0.9375rem] tabular-nums">
                            {option.note}
                          </span>
                        </span>
                      </label>
                    ))}
                  </div>
                )}
              />
            </div>
            <div className="flex flex-wrap justify-end gap-2 border-t p-4">
              <Button type="button" variant="outline" onClick={close}>
                Cancel
              </Button>
              <form.AppForm>
                <form.SubmitButton
                  label={chosen === 'wallet' ? `Pay ${formatRupiah(total)}` : 'Continue to payment'}
                  disabled={balance === undefined}
                  className="h-9 px-4"
                />
              </form.AppForm>
            </div>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

/** Control Center > Billing: buy pay-as-you-go tokens from the IDR wallet or
 * through the gateway — the design's presets, its custom field, and its Buy button. */
export default function TokenTopUpCard() {
  const walletQuery = useQuery(queries.billing.wallet())
  const [paying, setPaying] = React.useState(false)

  // The selection: the custom field wins while it carries a value; otherwise
  // the pressed preset.
  const form = useAppForm({
    defaultValues: { custom: '', preset: PRESETS[0] as number },
    onSubmit: () => {
      if (valid) setPaying(true)
    },
  })
  const { custom, preset } = useStore(form.store, (state) => state.values)
  const value = custom !== '' ? Number(custom) : preset
  const valid = value !== null && Number.isInteger(value) && value >= MIN_MILLIONS
  const total = valid ? value * IDR_PER_MILLION : 0

  const pickPreset = (n: number) => {
    form.setFieldValue('preset', n)
    form.setFieldValue('custom', '')
  }

  return (
    <Card className="w-full rounded-lg border-border/60 shadow-hairline">
      <div className="flex flex-wrap items-center justify-between gap-2 px-[1.125rem] py-[0.8125rem]">
        <span className="flex min-w-0 items-center gap-[0.5625rem]">
          <Sparkles className="size-[0.8125rem] shrink-0 text-ink-3" aria-hidden />
          <span className="text-ink-faint font-mono text-[0.6875rem] font-semibold tracking-[0.0625rem] uppercase">
            Top up AI tokens
          </span>
        </span>
        <span className="flex items-center gap-[0.3125rem] text-ink-3 text-[0.71875rem]">
          <Tag className="size-[0.6875rem]" aria-hidden />
          {formatRupiah(IDR_PER_MILLION)} per 1M tokens
        </span>
      </div>

      <form
        onSubmit={(e) => {
          e.preventDefault()
          void form.handleSubmit()
        }}
      >
        <div className="grid content-start gap-3.5 border-t border-input px-[1.125rem] py-4">
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
            {PRESETS.map((n) => {
              const selected = custom === '' && preset === n
              return (
                <button
                  key={n}
                  type="button"
                  aria-pressed={selected}
                  onClick={() => pickPreset(n)}
                  className={cn(
                    'focus-visible:ring-ring/50 grid content-start gap-1 rounded-[0.5625rem] border px-3 py-2.5 text-start outline-none focus-visible:ring-[0.1875rem]',
                    selected
                      ? 'border-accent-ink/40 bg-accent-ink/6'
                      : 'border-border bg-muted hover:bg-accent'
                  )}
                >
                  <span className="flex items-center justify-between gap-1">
                    <span
                      className={cn(
                        'text-xs leading-4 font-bold whitespace-nowrap',
                        selected ? 'text-accent-soft dark:text-accent-ink' : 'text-foreground'
                      )}
                    >
                      {n}M tokens
                    </span>
                    {n === MIN_MILLIONS && (
                      <span
                        className={cn(
                          'rounded-[0.25rem] px-1 py-px font-mono text-[0.6875rem] font-semibold tracking-[0.03125rem] uppercase',
                          selected
                            ? 'text-accent-soft dark:text-accent-ink bg-accent-ink/6'
                            : 'bg-foreground/8 text-ink-3'
                        )}
                      >
                        Min
                      </span>
                    )}
                  </span>
                  <span
                    className={cn(
                      'font-mono text-[0.6875rem] font-semibold tabular-nums',
                      selected ? 'text-accent-soft dark:text-accent-ink' : 'text-ink-3'
                    )}
                  >
                    {formatRupiah(n * IDR_PER_MILLION)}
                  </span>
                </button>
              )
            })}
          </div>

          <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
            <div className="border-border bg-background flex w-[17.25rem] max-w-full items-center gap-1.5 rounded-[0.5rem] border px-[0.6875rem] py-2">
              <label htmlFor="token-topup-custom" className="sr-only">
                Custom amount in millions of tokens
              </label>
              <span className="text-ink-faint text-[0.75rem]" aria-hidden="true">
                Custom
              </span>
              <form.Field
                name="custom"
                children={(field) => (
                  <NumberInput
                    id="token-topup-custom"
                    decimalScale={0}
                    thousandSeparator="."
                    decimalSeparator=","
                    allowNegative={false}
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onValueChange={field.handleChange}
                    placeholder={String(preset)}
                    className="h-auto min-w-0 flex-1 rounded-none border-0 bg-transparent p-0 text-xs font-bold shadow-none placeholder:text-ink-3 focus-visible:ring-0"
                  />
                )}
              />
              <span className="text-muted-foreground text-[0.75rem] font-medium whitespace-nowrap">
                M tokens
              </span>
            </div>
            <p className="text-ink-3 text-[0.71875rem]">Min. 10M tokens = Rp10.000 · steps of 1M</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5 border-t border-input px-[1.125rem] py-[0.6875rem]">
          <div className="text-ink-3 text-[0.71875rem]">
            Wallet ·{' '}
            {walletQuery.data ? (
              <span className="tabular-nums">{formatRupiah(walletQuery.data.balance_idr)}</span>
            ) : (
              <Skeleton className="inline-block h-3.5 w-16 align-middle" />
            )}{' '}
            available
          </div>
          <div className="flex items-center gap-3">
            <span className="flex items-baseline gap-[0.3125rem]">
              <span className="text-ink-3 text-[0.71875rem]">Total</span>
              <span className="text-[0.875rem] font-bold tabular-nums">
                {valid ? formatRupiah(total) : '–'}
              </span>
            </span>
            <Button
              type="submit"
              size="sm"
              // Dark text: white on the accent is 3.4:1, short of AA.
              className="bg-accent-ink hover:bg-accent-ink/90 h-[1.6875rem] gap-[0.3125rem] rounded-[0.4375rem] px-[0.6875rem] text-[0.75rem] font-bold text-[#0a0a0a] shadow-none"
              disabled={!valid}
            >
              <Zap className="size-[0.6875rem]" aria-hidden />
              {`Buy ${millions(value)} tokens`}
            </Button>
          </div>
        </div>
      </form>
      {valid && (
        <PayDialog
          tokens={value}
          total={total}
          open={paying}
          onOpenChange={setPaying}
          onPaid={() => form.setFieldValue('custom', '')}
        />
      )}
    </Card>
  )
}
