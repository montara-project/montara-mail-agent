import { toastProgress } from '@montara-mail/shared/lib/axios-error'
import { Button } from '@montara-mail/shared/ui/button'
import { Skeleton } from '@montara-mail/shared/ui/skeleton'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ChevronRight, FileText, Upload } from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import QueryState from '@/components/block/common/query-state'
import { SettingsCard } from '@/components/block/common/settings-card'
import ResumeDialog, { ResumeMeta } from '@/components/block/settings/resume-dialog'
import { MAX_RESUMES, RESUME_ACCEPT, resumeProblem } from '@/lib/api/dtos/settings/resume/schema'
import { queries } from '@/lib/api/queries'

function UploadButton({ full }: { full: boolean }) {
  const input = React.useRef<HTMLInputElement>(null)
  const create = useMutation(queries.resumes.create())

  const upload = async (file?: File) => {
    if (!file) return
    const problem = resumeProblem(file)
    if (problem) {
      toast.error(problem)
      return
    }
    const progress = toastProgress('Reading your CV...')
    try {
      await create.mutateAsync(file)
      progress.success('CV added. Open it to check the text.')
    } catch (error) {
      progress.error(error)
    }
  }

  return (
    <>
      <Button
        size="sm"
        variant="outline"
        disabled={full || create.isPending}
        title={full ? `You can keep at most ${MAX_RESUMES} CVs. Delete one first.` : undefined}
        onClick={() => input.current?.click()}
      >
        <Upload aria-hidden />
        Upload
      </Button>
      <input
        ref={input}
        type="file"
        accept={RESUME_ACCEPT}
        hidden
        onChange={(e) => {
          void upload(e.target.files?.[0])
          // Picking the same file again must fire change again.
          e.target.value = ''
        }}
      />
    </>
  )
}

/** The user's CVs, which job applications are written from. A CV opens on a click. */
export default function ResumeList() {
  const {
    data: resumes = [],
    isPending,
    isError,
    error,
    refetch,
  } = useQuery(queries.resumes.list())
  const [openId, setOpenId] = React.useState<string | null>(null)

  return (
    <SettingsCard
      icon={FileText}
      tone="ai"
      title="Your CVs"
      description="What the AI knows about you when it drafts a job application."
      count={resumes.length}
      noun={resumes.length === 1 ? 'CV' : 'CVs'}
      action={<UploadButton full={resumes.length >= MAX_RESUMES} />}
      footer={
        <p className="text-ink-3 text-[0.75rem] text-pretty">
          Only you can open these files. The text of the CV you pick for an application goes to your
          organization&apos;s AI provider. DOCX files convert best: after uploading a PDF with two
          columns, check its text.
        </p>
      }
    >
      <QueryState
        isPending={isPending}
        isError={isError}
        error={error}
        onRetry={() => void refetch()}
        isEmpty={resumes.length === 0}
        loading={<Skeleton className="m-2 h-10" />}
        empty={
          <p className="text-muted-foreground p-6 text-center text-sm text-balance">
            No CV yet. Upload one as PDF or DOCX, up to 5 MB.
          </p>
        }
      >
        <ul className="grid gap-0.5">
          {resumes.map((resume) => (
            <li key={resume.id}>
              <button
                type="button"
                aria-haspopup="dialog"
                className="hover:bg-muted focus-visible:ring-ring/50 flex w-full items-center gap-3 rounded-lg px-2 py-2.5 text-start outline-none focus-visible:ring-[0.1875rem]"
                onClick={() => setOpenId(resume.id)}
              >
                <span className="bg-muted grid size-7 shrink-0 place-items-center rounded-[0.5rem]">
                  <FileText className="text-muted-foreground size-[0.8125rem]" aria-hidden />
                </span>
                <span className="grid min-w-0 flex-1 gap-0.5">
                  <span className="truncate text-[0.84375rem] leading-[1.0625rem] font-semibold">
                    {resume.name}
                  </span>
                  <ResumeMeta resume={resume} />
                </span>
                <ChevronRight className="text-muted-foreground size-4 shrink-0" aria-hidden />
              </button>
            </li>
          ))}
        </ul>
      </QueryState>
      {openId && <ResumeDialog key={openId} id={openId} onClose={() => setOpenId(null)} />}
    </SettingsCard>
  )
}
