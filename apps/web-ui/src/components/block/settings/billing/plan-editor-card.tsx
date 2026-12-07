import { NumberInput } from '@montara-mail/shared/block/common/number-input'
import { toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { formatTokens } from '@montara-mail/shared/lib/string'
import { Button } from '@montara-mail/shared/ui/button'
import { Field, FieldDescription, FieldLabel } from '@montara-mail/shared/ui/field'
import { Input } from '@montara-mail/shared/ui/input'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { Textarea } from '@montara-mail/shared/ui/textarea'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Pencil, SlidersHorizontal } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'

import QueryState from '@/components/block/common/query-state'
import { SettingsCard } from '@/components/block/common/settings-card'
import SimpleAlertScrollableDialogForm from '@/components/block/common/simple-alert-scrollable-dialog-form'
import { queries } from '@/lib/api/queries'

const IDR = new Intl.NumberFormat('id-ID')

function formatPrice(plan: Models.BillingPlan) {
  if (plan.amount <= 0) return 'Rp0'
  const base = `Rp${IDR.format(plan.amount)}`
  const suffix = plan.billing_interval ? `/${plan.billing_interval}` : ''
  return `${base}${suffix}`
}

function parseOptionalPositiveInt(raw: string, label: string): number | null {
  const trimmed = raw.trim()
  if (trimmed === '') return null
  const num = Number(trimmed)
  if (!Number.isInteger(num) || num <= 0) {
    throw new Error(`${label} must be a positive integer or blank for unlimited`)
  }
  return num
}

function parseNonNegativeInt(raw: string, label: string): number {
  const trimmed = raw.trim()
  if (trimmed === '') return 0
  const num = Number(trimmed)
  if (!Number.isInteger(num) || num < 0) {
    throw new Error(`${label} must be 0 or greater`)
  }
  return num
}

function EditPlanDialog({ plan, onClose }: { plan: Models.BillingPlan; onClose: () => void }) {
  const update = useMutation(queries.billing.updatePlan())
  const [name, setName] = React.useState(plan.name)
  const [description, setDescription] = React.useState(plan.description)
  const [amount, setAmount] = React.useState(String(plan.amount))
  const [discountAmount, setDiscountAmount] = React.useState(String(plan.discount_amount || 0))
  const [weeklyTokens, setWeeklyTokens] = React.useState(
    plan.weekly_tokens !== null ? String(plan.weekly_tokens) : ''
  )
  const [maxMailboxes, setMaxMailboxes] = React.useState(
    plan.max_email_accounts !== null ? String(plan.max_email_accounts) : ''
  )
  const [maxOrgs, setMaxOrgs] = React.useState(
    plan.max_organizations !== null ? String(plan.max_organizations) : ''
  )

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const trimmedName = name.trim()
      if (!trimmedName) {
        throw new Error('Plan name is required')
      }
      const parsedAmount = parseNonNegativeInt(amount, 'Price (IDR)')
      const parsedDiscount = parseNonNegativeInt(discountAmount, 'Discount (IDR)')
      if (parsedDiscount > parsedAmount) {
        throw new Error('Discount cannot exceed the price')
      }
      const parsedWeekly = parseOptionalPositiveInt(weeklyTokens, 'Weekly tokens')
      const parsedMailboxes = parseOptionalPositiveInt(maxMailboxes, 'Max mailboxes')
      const parsedOrgs = parseOptionalPositiveInt(maxOrgs, 'Max organizations')

      await update.mutateAsync({
        code: plan.code,
        body: {
          name: trimmedName,
          description: description.trim(),
          amount: parsedAmount,
          discount_amount: parsedDiscount,
          discount_ends_at: parsedDiscount > 0 ? plan.discount_ends_at : null,
          max_email_accounts: parsedMailboxes,
          max_organizations: parsedOrgs,
          weekly_tokens: parsedWeekly,
        },
      })
      toast.success(`Plan "${plan.code}" updated`)
      onClose()
    } catch (error) {
      if (error instanceof Error && !('response' in error)) {
        toast.error(error.message)
      } else {
        toastAxiosError(error)
      }
    }
  }

  return (
    <SimpleAlertScrollableDialogForm
      open
      onOpenChange={(open) => !open && onClose()}
      onSubmit={handleSubmit}
      title={`Edit plan · ${plan.code}`}
      description="Changes apply immediately to quota enforcement and pricing."
      confirmText="Save changes"
      loading={update.isPending}
      size="md"
    >
      <div className="grid gap-4">
        <Field className="gap-1.5">
          <FieldLabel htmlFor="plan-name">Name</FieldLabel>
          <Input
            id="plan-name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={80}
            required
          />
        </Field>

        <Field className="gap-1.5">
          <FieldLabel htmlFor="plan-description">Description</FieldLabel>
          <Textarea
            id="plan-description"
            rows={3}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            maxLength={300}
          />
        </Field>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field className="gap-1.5">
            <FieldLabel htmlFor="plan-amount">Price (IDR)</FieldLabel>
            <NumberInput
              id="plan-amount"
              prefix="Rp"
              thousandSeparator="."
              decimalSeparator=","
              decimalScale={0}
              allowNegative={false}
              value={amount}
              onValueChange={setAmount}
            />
          </Field>

          <Field className="gap-1.5">
            <FieldLabel htmlFor="plan-discount">Discount (IDR)</FieldLabel>
            <NumberInput
              id="plan-discount"
              prefix="Rp"
              thousandSeparator="."
              decimalSeparator=","
              decimalScale={0}
              allowNegative={false}
              value={discountAmount}
              onValueChange={setDiscountAmount}
            />
          </Field>
        </div>

        <Field className="gap-1.5">
          <FieldLabel htmlFor="plan-weekly-tokens">Weekly tokens</FieldLabel>
          <NumberInput
            id="plan-weekly-tokens"
            thousandSeparator=","
            decimalScale={0}
            allowNegative={false}
            placeholder="Unlimited"
            value={weeklyTokens}
            onValueChange={setWeeklyTokens}
          />
          <FieldDescription>
            Leave blank for unlimited. Example: 50,000,000 for 50M tokens/week.
          </FieldDescription>
        </Field>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field className="gap-1.5">
            <FieldLabel htmlFor="plan-mailboxes">Max mailboxes</FieldLabel>
            <NumberInput
              id="plan-mailboxes"
              thousandSeparator=","
              decimalScale={0}
              allowNegative={false}
              placeholder="Unlimited"
              value={maxMailboxes}
              onValueChange={setMaxMailboxes}
            />
          </Field>

          <Field className="gap-1.5">
            <FieldLabel htmlFor="plan-orgs">Max organizations</FieldLabel>
            <NumberInput
              id="plan-orgs"
              thousandSeparator=","
              decimalScale={0}
              allowNegative={false}
              placeholder="Unlimited"
              value={maxOrgs}
              onValueChange={setMaxOrgs}
            />
          </Field>
        </div>
      </div>
    </SimpleAlertScrollableDialogForm>
  )
}

/** Super-user only (Cloud Edition): edit pricing and weekly token limits live. */
export default function PlanEditorCard() {
  const [editing, setEditing] = React.useState<Models.BillingPlan | null>(null)
  const { data: plans = [], isPending, isError, error, refetch } = useQuery(queries.billing.plans())

  return (
    <>
      <SettingsCard
        icon={SlidersHorizontal}
        tone="info"
        title="Manage plans"
        description="Edit weekly token quotas, limits, and pricing for Cloud Edition plans."
      >
        <QueryState
          isPending={isPending}
          isError={isError}
          error={error}
          onRetry={() => void refetch()}
          isEmpty={plans.length === 0}
          loading={
            <div className="grid gap-1.5">
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-14 w-full" />
            </div>
          }
          empty={<p className="text-ink-3 py-4 text-center text-xs">No plans configured.</p>}
        >
          <ul className="grid gap-1">
            {plans.map((plan) => (
              <li
                key={plan.code}
                className="bg-muted hover:bg-popover hover:border-input flex flex-wrap items-center justify-between gap-3 rounded-[0.5625rem] border border-transparent px-3 py-2.5 transition-colors duration-150 motion-reduce:transition-none"
              >
                <div className="grid min-w-0 flex-1 gap-0.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-[0.8125rem] font-semibold">{plan.name}</span>
                    <span className="text-ink-faint font-mono text-[0.6875rem]">{plan.code}</span>
                    <span className="text-muted-foreground font-mono text-[0.71875rem]">
                      {formatPrice(plan)}
                    </span>
                  </div>
                  <span className="text-ink-3 text-[0.71875rem]">
                    {plan.weekly_tokens !== null
                      ? `${formatTokens(plan.weekly_tokens)} tokens/week`
                      : 'Unlimited tokens'}
                    {' · '}
                    {plan.max_email_accounts !== null
                      ? `${plan.max_email_accounts} mailboxes`
                      : 'Unlimited mailboxes'}
                    {' · '}
                    {plan.max_organizations !== null
                      ? `${plan.max_organizations} orgs`
                      : 'Unlimited orgs'}
                  </span>
                </div>
                <Button
                  type="button"
                  variant="outline"
                  className="bg-muted border-border h-7 shrink-0 gap-1.5 px-2.5 text-[0.71875rem] font-semibold shadow-none pointer-coarse:h-11 [&_svg]:size-3"
                  onClick={() => setEditing(plan)}
                >
                  <Pencil aria-hidden />
                  Edit
                </Button>
              </li>
            ))}
          </ul>
        </QueryState>
      </SettingsCard>

      {editing && <EditPlanDialog plan={editing} onClose={() => setEditing(null)} />}
    </>
  )
}
