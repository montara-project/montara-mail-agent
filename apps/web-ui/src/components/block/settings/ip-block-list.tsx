import { parseDto } from '@montara-mail/shared/dtos'
import { useAppForm } from '@montara-mail/shared/hooks'
import { useDebounce } from '@montara-mail/shared/hooks/use-debounce'
import { toastAxiosError } from '@montara-mail/shared/lib/axios-error'
import { timeAgo } from '@montara-mail/shared/lib/date'
import { cn } from '@montara-mail/shared/lib/utils'
import { Button } from '@montara-mail/shared/ui/button'
import { FieldDescription } from '@montara-mail/shared/ui/field'
import { Input, InputWrapper } from '@montara-mail/shared/ui/input'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowUpRight, Ban, Info, Loader2, Plus, Search } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import type { Models } from '@/lib/api/models'

import { PageNav, PageRange, usePaged } from '@/components/block/common/page-nav'
import QueryState from '@/components/block/common/query-state'
import SectionHeading from '@/components/block/common/section-heading'
import { SettingsCard, SettingsPage } from '@/components/block/common/settings-card'
import SimpleAlertDialog from '@/components/block/common/simple-alert-dialog'
import SimpleAlertScrollableDialogForm from '@/components/block/common/simple-alert-scrollable-dialog-form'
import { IP_BLOCK_DURATIONS, IPBlockSchema } from '@/lib/api/dtos/settings/ip-block/schema'
import { queries } from '@/lib/api/queries'

const PAGE_SIZE = 10

const DURATION_OPTIONS = IP_BLOCK_DURATIONS.map((hours) => ({
  value: hours,
  label: {
    '1': '1 hour',
    '24': '24 hours',
    '168': '7 days',
    '720': '30 days',
    '0': 'Until removed',
  }[hours],
}))

/** "Manual · hello@montaramail.web.id", or what the server blamed: the source, then why. */
function blockSource(block: Models.IPBlock) {
  const auto = block.source === 'auto'
  const why = block.reason.trim() || (auto ? 'Repeated failures' : block.created_by_email)
  return `${auto ? 'Auto' : 'Manual'} · ${why || 'No reason given'}`
}

/** "Blocked 41 minutes ago · lifts in 19 minutes", the design's faint when line. */
function BlockMeta({ block }: { block: Models.IPBlock }) {
  return (
    <span className="text-ink-faint text-[0.71875rem] leading-[0.875rem]">
      Blocked {timeAgo(new Date(block.created_at))}
      {' · '}
      {block.expires_at ? `lifts ${timeAgo(new Date(block.expires_at))}` : 'until removed'}
    </span>
  )
}

function BlockRow({ block }: { block: Models.IPBlock }) {
  const [confirming, setConfirming] = React.useState(false)
  const remove = useMutation(queries.ipBlocks.delete())
  const auto = block.source === 'auto'

  return (
    <li className="bg-muted hover:bg-popover hover:border-input flex flex-wrap items-center gap-x-[0.6875rem] gap-y-2 rounded-[0.5625rem] border border-transparent px-2.5 py-[0.5625rem] transition-colors duration-150 motion-reduce:transition-none">
      <span
        className={cn(
          'grid size-7 shrink-0 place-items-center rounded-[0.5rem]',
          auto ? 'bg-warning/12 text-warning-ink' : 'bg-destructive/12 text-danger-ink'
        )}
      >
        <Ban className="size-[0.8125rem]" aria-hidden />
      </span>
      <span className="grid min-w-0 flex-1 gap-px">
        <span className="flex min-w-0 flex-wrap items-center gap-x-[0.4375rem] gap-y-1">
          <span className="min-w-0 font-mono text-[0.78125rem] leading-4 font-semibold wrap-anywhere">
            {block.network}
          </span>
          <span
            className={cn(
              'rounded-[0.25rem] px-[0.3125rem] py-px font-mono text-[0.6875rem] leading-3 font-semibold tracking-[0.025rem] uppercase',
              auto ? 'bg-warning/12 text-warning-ink' : 'bg-destructive/12 text-danger-ink'
            )}
          >
            {block.source}
          </span>
        </span>
        <span className="text-ink-3 text-[0.71875rem] leading-[0.875rem] text-pretty">
          {blockSource(block)}
        </span>
        <BlockMeta block={block} />
      </span>
      <Button
        variant="outline"
        className="bg-muted border-border h-7 shrink-0 px-2.5 text-[0.71875rem] font-semibold shadow-none pointer-coarse:h-11"
        aria-label={`Unblock ${block.network}`}
        disabled={remove.isPending}
        onClick={() => setConfirming(true)}
      >
        Unblock
      </Button>

      <SimpleAlertDialog
        title={`Unblock ${block.network}?`}
        description="Requests from it reach the app and the API again, and its count of failures starts over."
        open={confirming}
        onOpenChange={setConfirming}
        onConfirm={() =>
          remove.mutate(block.id, {
            onSuccess: () => {
              toast.success(`${block.network} unblocked`)
              setConfirming(false)
            },
            onError: toastAxiosError,
          })
        }
        confirmText="Unblock"
      />
    </li>
  )
}

function BlockDialog({ yourIP, onClose }: { yourIP?: string; onClose: () => void }) {
  const create = useMutation(queries.ipBlocks.create())
  const form = useAppForm({
    defaultValues: {
      address: '',
      reason: '',
      expires_in_hours: '24' as (typeof IP_BLOCK_DURATIONS)[number],
    },
    validators: { onSubmit: IPBlockSchema, onChange: IPBlockSchema },
    onSubmit: async ({ value }) => {
      const dto = parseDto(IPBlockSchema, value)
      try {
        const block = await create.mutateAsync({
          address: dto.address.trim(),
          reason: dto.reason.trim(),
          expires_in_hours: Number(dto.expires_in_hours),
        })
        toast.success(`${block.network} blocked`)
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
      title="Block an address"
      description="Requests from it are refused everywhere: sign-in, the app, the API and /mcp."
      confirmText="Block"
      loading={create.isPending}
      size="md"
    >
      <div className="grid gap-4">
        <div className="grid gap-2">
          <form.AppField
            name="address"
            children={(field) => (
              <field.TextField
                asterisk
                label="IP address or range"
                placeholder="203.0.113.7 or 203.0.113.0/24"
              />
            )}
          />
          <FieldDescription>
            A range can be as wide as /8 (IPv4) or /32 (IPv6).
            {yourIP && ` Your own address, ${yourIP}, can't be blocked from here.`}
          </FieldDescription>
        </div>
        <form.AppField
          name="reason"
          children={(field) => (
            <field.TextField label="Reason" placeholder="Scraping the sign-in page" />
          )}
        />
        <form.AppField
          name="expires_in_hours"
          children={(field) => <field.SelectField label="Block for" options={DURATION_OPTIONS} />}
        />
      </div>
    </SimpleAlertScrollableDialogForm>
  )
}

/** Shaped like the rows it stands in for. */
function Loading() {
  return (
    <div className="grid gap-0.5">
      {[0, 1].map((index) => (
        <div key={index} className="flex items-center gap-[0.6875rem] px-2.5 py-[0.5625rem]">
          <Skeleton className="size-7 rounded-[0.5rem]" />
          <div className="grid flex-1 gap-1.5">
            <Skeleton className="h-3.5 w-36" />
            <Skeleton className="h-3 w-56" />
          </div>
        </div>
      ))}
    </div>
  )
}

/**
 * The addresses the whole server refuses: blocked here by a super user, or by
 * the server itself after repeated failed sign-ins or rate-limit hits.
 */
export default function IPBlockList() {
  const [blocking, setBlocking] = React.useState(false)
  const [search, setSearch] = React.useState('')
  const debouncedSearch = useDebounce(search.trim(), 300)
  const { data, isPending, isFetching, isError, error, refetch } = useQuery(
    queries.ipBlocks.list(debouncedSearch)
  )
  const blocks = data?.data ?? []
  const auto = data?.metadata.auto
  const { page, setPage, pageCount, first, pageItems: pageBlocks } = usePaged(blocks, PAGE_SIZE)

  React.useEffect(() => {
    setPage(0)
  }, [debouncedSearch, setPage])

  return (
    <SettingsPage>
      <SectionHeading
        title="IP Block"
        description={
          auto
            ? `Blocked addresses can't reach the app or the API. The server also blocks an address for ${auto.block_minutes} minutes after ${auto.failed_sign_ins} failed sign-ins or ${auto.rate_limit_hits} rate-limit hits within ${auto.window_minutes} minutes.`
            : "Blocked addresses can't reach the app or the API."
        }
      />

      <SettingsCard
        icon={Ban}
        tone="warning"
        title="Blocked addresses"
        description="Addresses and ranges that cannot reach your mail"
        action={
          <Button
            variant="outline"
            className="bg-muted border-border h-7 gap-1.5 px-[0.6875rem] text-[0.75rem] font-semibold shadow-none pointer-coarse:h-11 [&_svg]:size-[0.6875rem]"
            onClick={() => setBlocking(true)}
          >
            <Plus />
            Block address
          </Button>
        }
        footer={
          <>
            <p className="text-ink-3 flex items-start gap-[0.3125rem] text-[0.71875rem] leading-[0.875rem]">
              <Info className="mt-px size-[0.6875rem] shrink-0" aria-hidden />
              Auto-blocks lift on their own · manual blocks stay until you remove them
            </p>
            <Link
              to="/settings/security"
              className="text-muted-foreground hover:text-foreground focus-visible:ring-ring/50 pointer-coarse:h-11 inline-flex items-center gap-1 rounded-[0.3125rem] text-[0.71875rem] leading-[0.875rem] font-semibold transition-colors duration-150 outline-none focus-visible:ring-[0.1875rem] motion-reduce:transition-none"
            >
              Block log
              <ArrowUpRight className="size-[0.6875rem]" aria-hidden />
            </Link>
          </>
        }
      >
        <InputWrapper className="mb-2 w-auto">
          <Search aria-hidden />
          <Input
            type="search"
            placeholder="Search IP, reason, source, or email…"
            aria-label="Search blocked addresses"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          {isFetching && !isPending && (
            <Loader2 className="text-muted-foreground size-3.5 animate-spin" aria-hidden />
          )}
        </InputWrapper>
        <QueryState
          isPending={isPending}
          isError={isError}
          error={error}
          onRetry={() => refetch()}
          isEmpty={blocks.length === 0}
          loading={<Loading />}
          empty={
            <div className="grid justify-items-center gap-2 py-6 text-center">
              <span className="bg-muted grid size-9 place-items-center rounded-[0.625rem]">
                <Ban className="text-ink-3 size-4" aria-hidden />
              </span>
              <p className="text-[0.84375rem] leading-[1.0625rem] font-semibold">
                {debouncedSearch ? 'No matching blocked addresses' : 'No blocked addresses'}
              </p>
              <p className="text-ink-3 text-[0.75rem] leading-[0.9375rem]">
                {debouncedSearch
                  ? 'Try another IP address, reason, or source.'
                  : 'Addresses you block, and the ones the server blocks on its own, show here.'}
              </p>
            </div>
          }
        >
          <ul className="grid gap-0.5">
            {pageBlocks.map((block) => (
              <BlockRow key={block.id} block={block} />
            ))}
          </ul>
          {pageCount > 1 && (
            <div className="mt-2 flex flex-wrap items-center justify-between gap-2 px-2.5">
              <PageRange first={first} count={pageBlocks.length} total={blocks.length} />
              <PageNav
                page={page}
                pageCount={pageCount}
                onChange={setPage}
                label="Blocked address pages"
              />
            </div>
          )}
        </QueryState>
      </SettingsCard>

      {blocking && (
        <BlockDialog yourIP={data?.metadata.your_ip} onClose={() => setBlocking(false)} />
      )}
    </SettingsPage>
  )
}
