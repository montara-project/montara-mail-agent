import type { AxiosItemResponse, AxiosListResponse } from '@montara-mail/shared/types/api'

import type { Models } from '../../models'
import type { MailSendBody } from './email-account'

export type AgentConversationBody = {
  email_account_id: string
}

/**
 * A queued draft as the user edited it. `updated_at` is the draft's when they
 * opened it: the API answers 409 when somebody else saved it since.
 */
export type DraftBody = MailSendBody & { updated_at?: string }

export type AgentConversationDetail = {
  conversation: Models.AgentConversation
  messages: Models.AgentMessage[]
  actions: Models.AgentAction[]
}

export type AgentResources = {
  conversations: (organizationId: string) => Promise<AxiosListResponse<Models.AgentConversation>>
  createConversation: (
    body: AgentConversationBody
  ) => Promise<AxiosItemResponse<Models.AgentConversation>>
  /** The conversation with its messages and actions, one answer redraws the panel. */
  conversation: (id: string) => Promise<AxiosItemResponse<AgentConversationDetail>>
  deleteConversation: (id: string) => Promise<{ data: { message?: string } }>
  drafts: (organizationId: string, status?: string) => Promise<AxiosListResponse<Models.AgentDraft>>
  approveAction: (id: string) => Promise<AxiosItemResponse<Models.AgentAction>>
  denyAction: (id: string) => Promise<AxiosItemResponse<Models.AgentAction>>
  /** Saves the user's changes to a queued draft; files are only sent, never kept. */
  updateDraft: (
    id: string,
    body: Omit<DraftBody, 'attachments'>
  ) => Promise<AxiosItemResponse<Models.AgentDraft>>
  /** Sends the draft: as it is, or as the user edited it when there is a body. */
  approveDraft: (id: string, body?: DraftBody) => Promise<AxiosItemResponse<Models.AgentDraft>>
  discardDraft: (id: string) => Promise<AxiosItemResponse<Models.AgentDraft>>
}
