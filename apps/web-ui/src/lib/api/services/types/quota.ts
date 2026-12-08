import type { AxiosItemResponse, AxiosListResponse } from '@montara-mail/shared/types/api'

import type { Models } from '../../models'

export type QuotaResources = {
  status: () => Promise<AxiosItemResponse<Models.QuotaStatus>>
  listTopups: (params: {
    offset: number
    limit: number
  }) => Promise<AxiosListResponse<Models.TokenTopup>>
  topup: (id: string) => Promise<AxiosItemResponse<Models.TokenTopup>>
  createTopup: (body: Models.TopupBody) => Promise<AxiosItemResponse<Models.TopupCheckout>>
}
