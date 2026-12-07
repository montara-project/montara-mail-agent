import type { AxiosItemResponse, AxiosListResponse } from '@montara-mail/shared/types/api'

import type { Models } from '../../models'

export type BillingPlanUpdateBody = {
  name: string
  description: string
  amount: number
  discount_amount: number
  discount_ends_at: string | null
  max_email_accounts: number | null
  max_organizations: number | null
  weekly_tokens: number | null
}

export type BillingResources = {
  plans: () => Promise<AxiosListResponse<Models.BillingPlan>>
  updatePlan: (
    code: string,
    body: BillingPlanUpdateBody
  ) => Promise<AxiosItemResponse<Models.BillingPlan>>
  subscription: () => Promise<AxiosItemResponse<Models.Subscription | null>>
  checkout: (body: { plan_code: string }) => Promise<AxiosItemResponse<Models.Subscription>>
  autoRenew: (body: { enabled: boolean }) => Promise<AxiosItemResponse<unknown>>
  wallet: () => Promise<AxiosItemResponse<Models.WalletBalance>>
  walletTopups: (params: {
    offset: number
    limit: number
  }) => Promise<AxiosListResponse<Models.WalletTopup>>
  walletTopup: (body: { amount_idr: number }) => Promise<AxiosItemResponse<Models.WalletTopup>>
  walletTopupById: (id: string) => Promise<AxiosItemResponse<Models.WalletTopup>>
}
