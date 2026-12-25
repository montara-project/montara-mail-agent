import { requiredString } from '@montara-mail/shared/lib/validation'
import z from 'zod'

import { formatBytes } from '../../mail/attachments'

/** The API's limits (internal/dtos/resume.go). */
export const MAX_RESUMES = 10
const MAX_RESUME_BYTES = 5 * 1024 * 1024
const MAX_RESUME = 20000
const MAX_RESUME_NAME = 200

/** What the file picker offers; the API converts nothing else. */
export const RESUME_ACCEPT = '.pdf,.docx'

/** Why a file cannot be uploaded as a CV, or null when it can. */
export function resumeProblem(file: File) {
  if (!/\.(pdf|docx)$/i.test(file.name)) return 'Choose a PDF or DOCX file.'
  if (file.size > MAX_RESUME_BYTES)
    return `The file may be at most ${formatBytes(MAX_RESUME_BYTES)}.`
  return null
}

/** Counts characters as the API does: an emoji is one, not two. */
const atMost = (limit: number) => (text: string) => [...text].length <= limit

export const ResumeSchema = z.object({
  name: requiredString('name').refine(
    atMost(MAX_RESUME_NAME),
    `The name must be at most ${MAX_RESUME_NAME} characters.`
  ),
  content: requiredString('CV text').refine(
    atMost(MAX_RESUME),
    `The CV must be at most ${MAX_RESUME.toLocaleString('en-US')} characters.`
  ),
})

export type ResumeDto = z.infer<typeof ResumeSchema>
