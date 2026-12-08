import type { LLMProviderResources, LLMProviderScope } from './types/llm-provider'

import { api } from '../client-fetch'

const path = (scope: LLMProviderScope) =>
  scope ? `/v1/organizations/${scope}/llm-provider` : '/v1/llm-providers/platform'

const resources = (): LLMProviderResources => ({
  list: () => api.get('/v1/llm-providers'),
  save: (scope, body) => api.put(path(scope), body),
  delete: (scope) => api.delete(path(scope)),
  models: (scope, body) => api.post(`${path(scope)}/models`, body),
  setScope: (id, scope) =>
    api.put(`/v1/llm-providers/${id}/scope`, { organization_id: scope ?? '' }),
})

export const llmProviderServices = resources()
