import { useAppForm } from '@montara-mail/shared/hooks'
import { Button } from '@montara-mail/shared/ui/button'
import { Input, InputWrapper } from '@montara-mail/shared/ui/input'
import { Link, useNavigate } from '@tanstack/react-router'
import { Search, SlidersHorizontal, SquarePen } from 'lucide-react'
import React from 'react'

import ComposeSheet from '@/components/block/mail/compose-sheet'
import { useMailAccounts } from '@/components/layout/mail/mail-panel'
import { SEARCH_KEYS } from '@/components/layout/mail/mail-search'

/** Search mail (lands in Mail with the term), Filter (lives in Mail), and Compose. */
export function DashboardToolbar() {
  const navigate = useNavigate()
  const { data: accounts } = useMailAccounts()
  const searchRef = React.useRef<HTMLInputElement>(null)
  const [composing, setComposing] = React.useState(false)

  const form = useAppForm({
    defaultValues: { q: '' },
    onSubmit: async ({ value }) => {
      const q = value.q.trim()
      if (q) await navigate({ to: '/mail', search: { q } })
    },
  })

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        searchRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  return (
    <div className="flex flex-wrap items-center gap-3">
      <form
        onSubmit={(event) => {
          event.preventDefault()
          void form.handleSubmit()
        }}
        className="min-w-56 flex-1"
      >
        <InputWrapper className="bg-card border-border gap-2 rounded-md">
          <Search className="size-[0.9375rem]" />
          <form.Field
            name="q"
            children={(field) => (
              <Input
                ref={searchRef}
                placeholder="Search messages, senders or attachments"
                aria-label="Search mail"
                value={field.state.value}
                onBlur={field.handleBlur}
                onChange={(event) => field.handleChange(event.target.value)}
                className="text-[0.84375rem] pointer-coarse:text-base"
              />
            )}
          />
          <kbd className="bg-secondary rounded-tag px-1.5 py-0.5 font-sans text-[0.71875rem] font-semibold text-muted-foreground">
            {SEARCH_KEYS}
          </kbd>
        </InputWrapper>
      </form>
      <Button
        asChild
        variant="outline"
        className="bg-card border-border text-muted-foreground text-[0.84375rem] shadow-none"
      >
        <Link to="/mail">
          <SlidersHorizontal className="size-3.5" />
          Filter
        </Link>
      </Button>
      <Button
        onClick={() => setComposing(true)}
        disabled={!accounts?.length}
        className="gap-[0.4375rem] px-3.5 text-[0.84375rem] font-bold"
      >
        <SquarePen className="size-3.5" />
        Compose
      </Button>
      <ComposeSheet
        open={composing}
        onOpenChange={setComposing}
        accounts={accounts}
        defaultAccountId={accounts?.[0]?.id}
      />
    </div>
  )
}
