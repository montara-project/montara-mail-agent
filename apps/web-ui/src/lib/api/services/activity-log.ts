import type { ActivityLogResources } from './types/activity-log'

import { api } from '../client-fetch'

const path = '/v1/me/activity-logs'
const organizationPath = (organizationId: string) =>
  `/v1/organizations/${organizationId}/activity-logs`

const resources = (): ActivityLogResources => ({
  mine: (params) => api.get(path, { params }),
  byOrganization: (organizationId, params) => api.get(organizationPath(organizationId), { params }),
})

export const activityLogServices = resources()
