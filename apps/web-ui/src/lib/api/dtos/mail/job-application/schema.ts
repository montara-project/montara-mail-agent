import { requiredString } from '@montara-mail/shared/lib/validation'
import z from 'zod'

import { allEmails } from '../recipients'

/** The API's limits (dtos.JobApplicationBody). */
const MAX_JOB_POST = 20000
const MAX_NOTES = 2000

export const JobApplicationSchema = z.object({
  from: requiredString('mailbox'),
  to: requiredString('recruiter email').refine(
    (value) => allEmails([value]),
    'Enter one valid email address.'
  ),
  resume_id: requiredString('CV'),
  job_post: requiredString('job post').max(
    MAX_JOB_POST,
    `The job post must be at most ${MAX_JOB_POST.toLocaleString('en-US')} characters.`
  ),
  notes: z
    .string()
    .trim()
    .max(MAX_NOTES, `The notes must be at most ${MAX_NOTES.toLocaleString('en-US')} characters.`),
})

export type JobApplicationDto = z.infer<typeof JobApplicationSchema>

/** The API's body; the mailbox it is sent from is in the path. */
export type JobApplicationBody = Omit<JobApplicationDto, 'from'> & { agent_bot_id?: string }
