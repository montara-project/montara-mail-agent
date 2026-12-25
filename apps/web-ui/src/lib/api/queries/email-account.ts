import { mutationOptions, queryOptions } from '@tanstack/react-query'

import { getQueryClient } from '@/lib/providers/react-query'

import type { JobApplicationBody } from '../dtos/mail/job-application/schema'
import type { MailPruneBody } from '../dtos/settings/mail-prune/schema'
import type { Models } from '../models'
import type {
  EmailAccountBody,
  MailSendBody,
  OAuthFinishBody,
} from '../services/types/email-account'

import { services } from '../services'
import { AGENT_QUERY_KEY } from './agent'
import { MAIL_QUERY_KEY } from './mail'
import { ORGANIZATION_QUERY_KEY } from './organization'

const EMAIL_ACCOUNT_QUERY_KEY = 'email-accounts'

/** Everything a connect, sync or disconnect changes: accounts, their mail, the dashboard. */
function invalidateMailboxes() {
  const qc = getQueryClient()
  qc.invalidateQueries({ queryKey: [EMAIL_ACCOUNT_QUERY_KEY] })
  qc.invalidateQueries({ queryKey: [MAIL_QUERY_KEY] })
  qc.invalidateQueries({ queryKey: [ORGANIZATION_QUERY_KEY, 'stats'] })
}

/** An organization's accounts, polled while a new one waits for its first sync. */
const list = (organizationId?: string) =>
  queryOptions({
    queryKey: [EMAIL_ACCOUNT_QUERY_KEY, 'list', organizationId],
    queryFn: async () => {
      const res = await services.emailAccounts.list(organizationId!)
      return res.data.data
    },
    enabled: !!organizationId,
    refetchInterval: (query) =>
      query.state.data?.some((account) => !account.synced_at && !account.sync_error) ? 3000 : false,
  })

const create = (organizationId: string) =>
  mutationOptions({
    mutationFn: async (body: EmailAccountBody) => {
      const res = await services.emailAccounts.create(organizationId, body)
      return res.data.data
    },
    onSuccess: invalidateMailboxes,
  })

const sync = () =>
  mutationOptions({
    mutationFn: async (id: string) => {
      const res = await services.emailAccounts.sync(id)
      return res.data.data
    },
    onSettled: invalidateMailboxes,
  })

/**
 * Starts connecting a mailbox over OAuth: the server returns the provider's
 * consent URL and the browser goes there. The account itself is created when
 * the provider sends the user back to the server.
 */
const oauthConnect = (organizationId: string, provider: Models.EmailProvider) =>
  mutationOptions({
    mutationFn: async () => {
      const res = await services.emailAccounts.oauthConnect(organizationId, provider)
      return res.data.data.auth_url
    },
  })

/** Finishes an OAuth connection the provider sent the browser back from. */
const oauthFinish = () =>
  mutationOptions({
    mutationFn: async ({ provider, ...body }: OAuthFinishBody & { provider: string }) => {
      const res = await services.emailAccounts.oauthFinish(provider, body)
      return res.data.data
    },
    onSettled: invalidateMailboxes,
  })

const del = () =>
  mutationOptions({
    mutationFn: async (id: string) => {
      const res = await services.emailAccounts.delete(id)
      return res.data
    },
    onSuccess: invalidateMailboxes,
  })

/** How long one account keeps synced mail. */
const setPrune = () =>
  mutationOptions({
    mutationFn: async ({ id, ...body }: MailPruneBody & { id: string }) => {
      const res = await services.emailAccounts.setPrune(id, body)
      return res.data.data
    },
    onSuccess: () => getQueryClient().invalidateQueries({ queryKey: [EMAIL_ACCOUNT_QUERY_KEY] }),
  })

/** Drops the account's old synced mail now. */
const prune = () =>
  mutationOptions({
    mutationFn: async (id: string) => {
      const res = await services.emailAccounts.prune(id)
      return res.data.data
    },
    onSuccess: invalidateMailboxes,
  })

/** Moves an account to another of the user's organizations; the mail and the
 * agent data attached to it travel along. */
const transfer = () =>
  mutationOptions({
    mutationFn: async ({ id, organization_id }: { id: string; organization_id: string }) => {
      const res = await services.emailAccounts.transfer(id, { organization_id })
      return res.data.data
    },
    onSettled: invalidateMailboxes,
  })

/** Sends a new mail from an account. The copy in Sent arrives with the next sync. */
const send = () =>
  mutationOptions({
    mutationFn: async ({ accountId, body }: { accountId: string; body: MailSendBody }) => {
      const res = await services.emailAccounts.send(accountId, body)
      return res.data
    },
  })

/** Has the AI draft a job application, which then waits in the drafts queue. */
const draftApplication = () =>
  mutationOptions({
    mutationFn: async ({ accountId, body }: { accountId: string; body: JobApplicationBody }) => {
      const res = await services.emailAccounts.draftApplication(accountId, body)
      return res.data.data
    },
    onSuccess: () => getQueryClient().invalidateQueries({ queryKey: [AGENT_QUERY_KEY] }),
  })

export const emailAccountQueries = {
  list,
  create,
  sync,
  oauthConnect,
  oauthFinish,
  send,
  draftApplication,
  setPrune,
  prune,
  delete: del,
  transfer,
} as const
