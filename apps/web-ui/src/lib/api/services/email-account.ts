import type { EmailAccountResources } from './types/email-account'

import { api } from '../client-fetch'
import { withAttachments } from '../dtos/mail/attachments'

const organizationPath = (organizationId: string) =>
  `/v1/organizations/${organizationId}/email-accounts`
const path = '/v1/email-accounts'

const resources = (): EmailAccountResources => ({
  list: (organizationId) => api.get(organizationPath(organizationId)),
  create: (organizationId, body) => api.post(organizationPath(organizationId), body),
  delete: (id) => api.delete(`${path}/${id}`),
  transfer: (id, body) => api.post(`${path}/${id}/transfer`, body),
  sync: (id) => api.post(`${path}/${id}/sync`),
  setPrune: (id, body) => api.put(`${path}/${id}/prune`, body),
  prune: (id) => api.post(`${path}/${id}/prune`),
  send: (id, { attachments, ...body }) =>
    api.post(`${path}/${id}/send`, withAttachments(body, attachments)),
  draftApplication: (id, body) => api.post(`${path}/${id}/application-drafts`, body),
  mails: (id, params) => api.get(`${path}/${id}/mails`, { params }),
  oauthFinish: (provider, body) =>
    api.post(`${path}/oauth/${encodeURIComponent(provider)}/finish`, body),
  oauthConnect: (organizationId, provider) =>
    api.post(`${organizationPath(organizationId)}/oauth/${encodeURIComponent(provider)}`),
})

export const emailAccountServices = resources()
