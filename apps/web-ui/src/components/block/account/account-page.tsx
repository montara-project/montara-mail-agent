import { axiosErrorMessage } from '@montara-mail/shared/lib/axios-error'
import { useMutation } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import React from 'react'
import { toast } from 'sonner'

import ConnectorList from '@/components/block/account/connector-list'
import MailAccountList from '@/components/block/account/mail-account-list'
import { SettingsPage } from '@/components/block/common/settings-card'
import { maskEmails, useHideEmails } from '@/hooks/use-hide-emails'
import { queries } from '@/lib/api/queries'

export type AccountSearch = {
  oauth?: string
  code?: string
  state?: string
  error?: string
  /** The label the account list is filtered to; the page's tabs and the sidebar's views set it. */
  view?: string
}

/** The mailbox providers the API connects over OAuth (apps/api mailoauth). */
const MAIL_OAUTH_PROVIDERS = ['gmail', 'outlook', 'yahoo', 'zoho']

function AccountOAuthOutcome({ search }: { search: AccountSearch }) {
  const { oauth, code, state, error } = search
  const navigate = useNavigate()
  const { hidden } = useHideEmails()
  const finish = useMutation(queries.emailAccounts.oauthFinish())
  // React runs the effect twice in development; a code is good for one exchange.
  const started = React.useRef(false)

  React.useEffect(() => {
    const hasCallback = Boolean(oauth && code && state)
    if (started.current || (!error && !hasCallback)) return
    started.current = true
    void navigate({ to: '/account', search: {}, replace: true })

    if (error || !oauth || !code || !state) {
      toast.error(error ?? 'The sign-in came back incomplete')
      return
    }
    // The link is outside input: only a known provider may name the API path.
    if (!MAIL_OAUTH_PROVIDERS.includes(oauth)) {
      toast.error('The sign-in came back from an unknown provider')
      return
    }

    finish.mutate(
      { provider: oauth, code, state },
      {
        onSuccess: ({ email }) => {
          const displayEmail = hidden ? maskEmails(email) : email
          toast.success(`${displayEmail} connected; its mail is syncing`)
        },
        onError: (err) => toast.error(axiosErrorMessage(err)),
      }
    )
  }, [oauth, code, state, error, hidden, navigate, finish])

  return null
}

export default function AccountPage({ search }: { search: AccountSearch }) {
  return (
    <SettingsPage>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-6">
        <AccountOAuthOutcome search={search} />
        <MailAccountList />
        <ConnectorList />
      </div>
    </SettingsPage>
  )
}
