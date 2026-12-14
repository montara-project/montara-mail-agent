import { useAppForm } from '@montara-mail/shared/hooks'
import { toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { formatRupiah, formatTokens } from '@montara-mail/shared/lib/string'
import { requiredString } from '@montara-mail/shared/lib/validation'
import { Button } from '@montara-mail/shared/ui/button'
import { FieldDescription } from '@montara-mail/shared/ui/field'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Pencil, SlidersHorizontal } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'
import z from 'zod'

import type { Models } from '@/lib/api/models'

import QueryState from '@/components/block/common/query-state'
import { SettingsCard } from '@/components/block/common/settings-card'
import SimpleAlertScrollableDialogForm from '@/components/block/common/simple-alert-scrollable-dialog-form'
import { queries } from '@/lib/api/queries'

function formatPrice(plan: Models.BillingPlan) {
  if (plan.amount <= 0) return 'Rp0'
  const base = formatRupiah(plan.amount)
  const suffix = plan.billing_interval ? `/${plan.billing_interval}` : ''
  return `${base}${suffix}`
}

function parseOptionalPositiveInt(raw: string): number | null {
  const trimmed = raw.trim()
  if (trimmed === '') return null
  return Number(trimmed)
}

function parseNonNegativeInt(raw: string): number {
  const trimmed = raw.trim()
  if (trimmed === '') return 0
  return Number(trimmed)
}

const nonNegativeIntString = (label: string) =>
  z
    .string()
    .trim()
    .refine((raw) => {
      if (raw === '') return true
      const num = Number(raw)
      return Number.isInteger(num) && num >= 0
    }, `${label} must be 0 or greater`)

const optionalPositiveIntString = (label: string) =>
  z
    .string()
    .trim()
    .refine((raw) => {
      if (raw === '') return true
      const num = Number(raw)
      return Number.isInteger(num) && num > 0
    }, `${label} must be a positive integer or blank for unlimited`)

const BillingPlanFormSchema = z
  .object({
    name: requiredString('plan name').max(80, 'Plan name must be at most 80 characters.'),
    description: z.string().trim().max(300, 'Description must be at most 300 characters.'),
    amount: nonNegativeIntString('Price (IDR)'),
    discount_amount: nonNegativeIntString('Discount (IDR)'),
    weekly_tokens: optionalPositiveIntString('Weekly tokens'),
    max_email_accounts: optionalPositiveIntString('Max mailboxes'),
    max_organizations: optionalPositiveIntString('Max organizations'),
  })
  .refine((val) => parseNonNegativeInt(val.discount_amount) <= parseNonNegativeInt(val.amount), {
    message: 'Discount cannot exceed the price',
    path: ['discount_amount'],
  })

function EditPlanDialog({ plan, onClose }: { plan: Models.BillingPlan; onClose: () => void }) {
  const update = useMutation(queries.billing.updatePlan())
  const form = useAppForm({
    defaultValues: {
      name: plan.name,
      description: plan.description,
      amount: String(plan.amount),
      discount_amount: String(plan.discount_amount || 0),
      weekly_tokens: plan.weekly_tokens !== null ? String(plan.weekly_tokens) : '',
      max_email_accounts: plan.max_email_accounts !== null ? String(plan.max_email_accounts) : '',
      max_organizations: plan.max_organizations !== null ? String(plan.max_organizations) : '',
    },
    validators: { onSubmit: BillingPlanFormSchema, onChange: BillingPlanFormSchema },
    onSubmit: async ({ value }) => {
      try {
        const parsedDiscount = parseNonNegativeInt(value.discount_amount)
        await update.mutateAsync({
          code: plan.code,
          body: {
            name: value.name.trim(),
            description: value.description.trim(),
            amount: parseNonNegativeInt(value.amount),
            discount_amount: parsedDiscount,
            discount_ends_at: parsedDiscount > 0 ? plan.discount_ends_at : null,
            max_email_accounts: parseOptionalPositiveInt(value.max_email_accounts),
            max_organizations: parseOptionalPositiveInt(value.max_organizations),
            weekly_tokens: parseOptionalPositiveInt(value.weekly_tokens),
          },
        })
        toast.success(`Plan "${plan.code}" updated`)
        onClose()
      } catch (error) {
        toastAxiosError(error)
      }
    },
  })

  return (
    <SimpleAlertScrollableDialogForm
      open
      onOpenChange={(open) => !open && onClose()}
      onSubmit={(e) => {
        e.preventDefault()
        void form.handleSubmit()
      }}
      title={`Edit plan · ${plan.code}`}
      description="Changes apply immediately to quota enforcement and pricing."
      confirmText="Save changes"
      loading={update.isPending}
      size="md"
    >
      <div className="grid gap-4">
        <form.AppField
          name="name"
          children={(field) => <field.TextField asterisk label="Name" maxLength={80} />}
        />

        <form.AppField
          name="description"
          children={(field) => <field.TextareaField label="Description" rows={3} maxLength={300} />}
        />

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <form.AppField
            name="amount"
            children={(field) => (
              <field.NumberField
                label="Price (IDR)"
                prefix="Rp"
                thousandSeparator="."
                decimalSeparator=","
                decimalScale={0}
                allowNegative={false}
              />
            )}
          />

          <form.AppField
            name="discount_amount"
            children={(field) => (
              <field.NumberField
                label="Discount (IDR)"
                prefix="Rp"
                thousandSeparator="."
                decimalSeparator=","
                decimalScale={0}
                allowNegative={false}
              />
            )}
          />
        </div>

        <div className="grid gap-1.5">
          <form.AppField
            name="weekly_tokens"
            children={(field) => (
              <field.NumberField
                label="Weekly tokens"
                thousandSeparator=","
                decimalScale={0}
                allowNegative={false}
                placeholder="Unlimited"
              />
            )}
          />
          <FieldDescription>
            Leave blank for unlimited. Example: 50,000,000 for 50M tokens/week.
          </FieldDescription>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <form.AppField
            name="max_email_accounts"
            children={(field) => (
              <field.NumberField
                label="Max mailboxes"
                thousandSeparator=","
                decimalScale={0}
                allowNegative={false}
                placeholder="Unlimited"
              />
            )}
          />

          <form.AppField
            name="max_organizations"
            children={(field) => (
              <field.NumberField
                label="Max organizations"
                thousandSeparator=","
                decimalScale={0}
                allowNegative={false}
                placeholder="Unlimited"
              />
            )}
          />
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
