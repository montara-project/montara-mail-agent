import { parseDto } from '@montara-mail/shared/dtos'
import { useAppForm } from '@montara-mail/shared/hooks'
import { toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { cn } from '@montara-mail/shared/lib/utils'
import { FieldDescription } from '@montara-mail/shared/ui/field'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Plus, Server } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'

import googleLogo from '@/assets/brands/google.svg'
import gmailLogo from '@/assets/connectors/gmail.svg'
import icloudLogo from '@/assets/connectors/icloud.svg'
import larkLogo from '@/assets/connectors/lark.svg'
import outlookLogo from '@/assets/connectors/outlook.svg'
import protonLogo from '@/assets/connectors/proton.svg'
import yahooLogo from '@/assets/connectors/yahoo.svg'
import zohoLogo from '@/assets/connectors/zoho.svg'
import { providerColor } from '@/components/block/common/provider-badge'
import SimpleAlertScrollableDialogForm from '@/components/block/common/simple-alert-scrollable-dialog-form'
import { useActiveOrganization } from '@/hooks/use-active-organization'
import { useHideEmails } from '@/hooks/use-hide-emails'
import {
  EmailAccountFormSchema,
  ImapAccountFormSchema,
} from '@/lib/api/dtos/account/email-account/schema'
import { queries } from '@/lib/api/queries'

import ProviderConnectDialog from './provider-connect-dialog'

export type Connector = {
  id: Models.EmailProvider
  name: string
  description: string
  logo?: string
  /**
   * The brand a user signs in with over OAuth, e.g. a Gmail mailbox signs in
   * at Google. Empty for the providers with no OAuth sign-in: iCloud and
   * Lark offer none publicly, and IMAP is a protocol, not a brand.
   */
  oauthName?: string
  /** The OAuth button's logo; falls back to the tile's brand logo. */
  oauthLogo?: string
  /** No app password way in: the provider turned password IMAP sign-in off. */
  oauthOnly?: boolean
  /** Where the user gets the app password the connection signs in with. */
  help: string
}

// Brand logos from thesvg.org; IMAP has no brand, so it keeps a generic icon.
export const CONNECTORS: Connector[] = [
  {
    id: 'gmail',
    name: 'Gmail',
    description: 'Google and Workspace mail',
    logo: gmailLogo,
    oauthName: 'Google',
    oauthLogo: googleLogo,
    help: 'Turn on 2-Step Verification, then create an app password under Google Account › Security › App passwords.',
  },
  {
    id: 'outlook',
    name: 'Outlook',
    description: 'Outlook.com and Microsoft 365',
    logo: outlookLogo,
    oauthName: 'Microsoft',
    // Microsoft turned Basic (password) IMAP sign-in off for Outlook.com and
    // Microsoft 365, app passwords included.
    oauthOnly: true,
    help: 'Outlook no longer accepts app passwords; sign in with Microsoft.',
  },
  {
    id: 'yahoo',
    name: 'Yahoo',
    description: 'Yahoo Mail',
    logo: yahooLogo,
    oauthName: 'Yahoo',
    help: 'Create an app password under Yahoo Account Security › Generate app password.',
  },
  {
    id: 'icloud',
    name: 'iCloud',
    description: 'iCloud Mail',
    logo: icloudLogo,
    help: 'Create an app-specific password at account.apple.com › Sign-In and Security.',
  },
  {
    id: 'lark',
    name: 'Lark',
    description: 'Lark Mail',
    logo: larkLogo,
    help: 'In Lark Mail, open Settings › Third-party email client, turn on IMAP/SMTP, and generate a password for this device.',
  },
  {
    id: 'zoho',
    name: 'Zoho',
    description: 'Zoho Mail',
    logo: zohoLogo,
    oauthName: 'Zoho',
    help: 'Turn on IMAP access in Zoho Mail settings, then create an app password under Zoho Accounts › Security › App passwords. Custom-domain or non-US accounts: use IMAP with the servers shown in Zoho Mail settings.',
  },
  {
    id: 'proton',
    name: 'Proton',
    description: 'Proton Mail via Bridge',
    logo: protonLogo,
    help: 'Sign in to Proton Mail Bridge on your host (STARTTLS mode), then enter the Bridge password and IMAP/SMTP details shown in Bridge settings.',
  },
  {
    id: 'imap',
    name: 'IMAP',
    description: 'Any provider with IMAP',
    help: 'Use the IMAP server your provider documents. The connection always uses TLS.',
  },
]

/**
 * A provider's brand logo on a tile tinted with its brand color; providers
 * without a brand token (lark, zoho, custom IMAP) get a muted tile, and IMAP
 * keeps a generic server icon.
 */
export function ProviderIcon({
  provider,
  className,
  tint = true,
}: {
  provider: Models.EmailProvider
  className?: string
  /** The brand-colored tile; off where a parent already colors the surface. */
  tint?: boolean
}) {
  const logo = CONNECTORS.find((c) => c.id === provider)?.logo
  const color = tint ? providerColor(provider) : undefined
  return (
    <span
      className={cn(
        'flex size-10 shrink-0 items-center justify-center rounded-md',
        !color && 'bg-muted',
        className
      )}
      style={
        color ? { backgroundColor: `color-mix(in srgb, ${color} 10%, transparent)` } : undefined
      }
    >
      {logo ? (
        <img src={logo} alt="" className="size-3/5 object-contain" />
      ) : (
        <Server className="size-1/2" />
      )}
    </span>
  )
}

/** The bordered tile a provider's logo sits on, on the account and connect cards. */
export const PROVIDER_TILE =
  'border-border bg-muted rounded-[0.6875rem] border [&>svg]:text-ink-3 [&>svg]:size-5'

/** Connects one provider's mailbox: signs in over IMAP first, so a wrong password is caught here. */
function ConnectForm({ connector, onClose }: { connector: Connector; onClose: () => void }) {
  const { organization } = useActiveOrganization()
  const mutation = useMutation(queries.emailAccounts.create(organization?.id ?? ''))
  const { mask } = useHideEmails()
  const isImap = connector.id === 'imap'
  const isProton = connector.id === 'proton'
  const hasServerFields = isImap || isProton
  const schema = hasServerFields ? ImapAccountFormSchema : EmailAccountFormSchema

  const form = useAppForm({
    defaultValues: {
      email: '',
      password: '',
      label: '',
      imap_host: isProton ? '127.0.0.1' : '',
      imap_port: isProton ? '1143' : '993',
      smtp_host: isProton ? '127.0.0.1' : '',
      smtp_port: isProton ? '1025' : '465',
    },
    validators: { onSubmit: schema, onChange: schema },
    onSubmit: async ({ value }) => {
      try {
        const dto = parseDto(schema, value)
        const account = await mutation.mutateAsync({
          provider: connector.id,
          email: dto.email,
          password: dto.password,
          label: dto.label || undefined,
          ...(hasServerFields && {
            imap_host: dto.imap_host,
            imap_port: Number(dto.imap_port),
            smtp_host: dto.smtp_host || undefined,
            smtp_port: Number(dto.smtp_port),
          }),
        })
        toast.success(`${mask(account.email)} connected; its mail is syncing`)
        onClose()
      } catch (error) {
        toastAxiosError(error)
      }
    },
  })

  return (
    <SimpleAlertScrollableDialogForm
      open
      onOpenChange={(open) => !open && onClose()}
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
      title={`Connect ${connector.name}`}
      description={connector.help}
      confirmText="Connect"
      loading={mutation.isPending}
      disabled={!organization}
      size="md"
    >
      <div className="grid gap-4">
        <form.AppField
          name="email"
          children={(field) => (
            <field.TextField
              asterisk
              label="Email"
              type="email"
              autoComplete="off"
              placeholder="you@example.com"
            />
          )}
        />
        <form.AppField
          name="password"
          children={(field) => (
            <field.PasswordField
              asterisk
              label={isProton ? 'Bridge password' : 'App password'}
              placeholder="xxxx xxxx xxxx xxxx"
            />
          )}
        />
        {hasServerFields && (
          <>
            <div className="grid grid-cols-[1fr_6rem] gap-3">
              <form.AppField
                name="imap_host"
                children={(field) => (
                  <field.TextField
                    asterisk
                    label="IMAP server"
                    placeholder={isProton ? '127.0.0.1' : 'imap.example.com'}
                  />
                )}
              />
              <form.AppField
                name="imap_port"
                children={(field) => (
                  <field.NumberField
                    asterisk
                    label="Port"
                    decimalScale={0}
                    thousandSeparator={false}
                    allowNegative={false}
                    maxLength={5}
                  />
                )}
              />
            </div>
            <div className="grid grid-cols-[1fr_6rem] gap-3">
              <form.AppField
                name="smtp_host"
                children={(field) => (
                  <field.TextField
                    label="SMTP server"
                    placeholder={isProton ? '127.0.0.1' : 'smtp. + the IMAP server'}
                  />
                )}
              />
              <form.AppField
                name="smtp_port"
                children={(field) => (
                  <field.NumberField
                    label="Port"
                    decimalScale={0}
                    thousandSeparator={false}
                    allowNegative={false}
                    maxLength={5}
                  />
                )}
              />
            </div>
          </>
        )}
        <form.AppField
          name="label"
          children={(field) => <field.TextField label="Label" placeholder="e.g. Work" />}
        />
        <FieldDescription>
          The password is stored encrypted and is only used to read this mailbox.
        </FieldDescription>
      </div>
    </SimpleAlertScrollableDialogForm>
  )
}

/** The way into a provider: its sign-in choice, or the app password form when it has no OAuth. */
export function ConnectDialog({
  connector,
  onClose,
}: {
  connector: Connector
  onClose: () => void
}) {
  // Only a provider the server has an OAuth client for offers the OAuth way in.
  const { data: oauthProviders, isPending } = useQuery(queries.auth.oauthProviders())
  if (isPending) return null

  // IMAP is a protocol and iCloud and Lark offer no public IMAP OAuth: they
  // only have the app password way in, straight to the form. So does a
  // provider whose OAuth client isn't configured, or when the list didn't
  // load. An OAuth-only provider never gets the form: a password can't work,
  // and its OAuth button answers clearly when the server can't serve it.
  const oauth = connector.oauthOnly || oauthProviders?.mailbox.includes(connector.id)
  return connector.oauthName && oauth ? (
    <ProviderConnectDialog key={connector.id} connector={connector} onClose={onClose} />
  ) : (
    <ConnectForm key={connector.id} connector={connector} onClose={onClose} />
  )
}

/**
 * The connectors this server can connect: an OAuth-only provider shows only
 * once the server answers that its OAuth client is configured.
 */
export function useConnectors() {
  const { data } = useQuery(queries.auth.oauthProviders())
  return CONNECTORS.filter((c) => !c.oauthOnly || data?.mailbox.includes(c.id))
}

/** Providers a mailbox can be connected from. */
export default function ConnectorList() {
  const connectors = useConnectors()
  const [connecting, setConnecting] = React.useState<Connector | null>(null)

  return (
    <section aria-labelledby="connectors-title" className="grid gap-3">
      <div>
        <h2 id="connectors-title" className="text-lg font-semibold">
          Connect an account
        </h2>
        <p className="text-muted-foreground text-sm">Add a mailbox from one of these providers.</p>
      </div>
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {connectors.map((connector) => (
          <button
            key={connector.id}
            type="button"
            onClick={() => setConnecting(connector)}
            className="bg-card border-border/60 hover:bg-accent/50 shadow-hairline focus-visible:ring-ring/50 flex h-[4.75rem] items-center gap-3 rounded-lg border p-[1.0625rem] text-left text-sm transition-colors outline-none focus-visible:ring-[0.1875rem]"
          >
            <ProviderIcon
              provider={connector.id}
              tint={false}
              className={cn(PROVIDER_TILE, '[&>img]:size-[1.375rem]')}
            />
            <div className="grid min-w-0 flex-1 gap-0.5">
              <span className="truncate leading-[1.0625rem] font-semibold">
                <span className="sr-only">Connect </span>
                {connector.name}
              </span>
              <span className="text-ink-3 truncate text-xs leading-[0.9375rem]">
                {connector.description}
              </span>
            </div>
            <Plus className="text-ink-faint size-4 shrink-0" aria-hidden />
          </button>
        ))}
      </div>
      {connecting && <ConnectDialog connector={connecting} onClose={() => setConnecting(null)} />}
    </section>
  )
}
