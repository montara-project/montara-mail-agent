import type { AgentResources } from './types/agent'

import { api } from '../client-fetch'
import { withAttachments } from '../dtos/mail/attachments'

const path = '/v1/agent'

const resources = (): AgentResources => ({
  conversations: (organizationId) =>
    api.get(`${path}/conversations`, { params: { organization_id: organizationId } }),
  createConversation: (body) => api.post(`${path}/conversations`, body),
  conversation: (id) => api.get(`${path}/conversations/${id}`),
  deleteConversation: (id) => api.delete(`${path}/conversations/${id}`),
  drafts: (organizationId, status) =>
    api.get(`${path}/drafts`, { params: { organization_id: organizationId, status } }),
  approveAction: (id) => api.post(`${path}/actions/${id}/approve`),
  denyAction: (id) => api.post(`${path}/actions/${id}/deny`),
  updateDraft: (id, body) => api.put(`${path}/drafts/${id}`, body),
  approveDraft: (id, mail) => {
    if (!mail) return api.post(`${path}/drafts/${id}/approve`)
    const { attachments, ...body } = mail
    return api.post(`${path}/drafts/${id}/approve`, withAttachments(body, attachments))
  },
  discardDraft: (id) => api.post(`${path}/drafts/${id}/discard`),
})

export const agentServices = resources()
