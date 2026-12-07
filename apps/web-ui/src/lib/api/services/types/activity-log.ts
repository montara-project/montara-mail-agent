import type { PaginateDto } from '@montara-mail/shared/dtos/paginate'
import type { AxiosListResponse } from '@montara-mail/shared/types/api'

import type { Models } from '../../models'

export type ActivityLogListParams = PaginateDto & { search?: string; sorted?: string }

export type ActivityLogResources = {
  /** The signed-in user's own activities. */
  mine: (params?: ActivityLogListParams) => Promise<AxiosListResponse<Models.ActivityLog>>
  /** One organization's activities. */
  byOrganization: (
    organizationId: string,
    params?: ActivityLogListParams
  ) => Promise<AxiosListResponse<Models.ActivityLog>>
}
