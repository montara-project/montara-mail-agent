import type { ISO8601DateString } from '@montara-mail/shared/types'

/** A CV the user uploaded, as the list shows it. */
export interface Resume {
  id: string
  created_at: ISO8601DateString
  updated_at: ISO8601DateString
  name: string
  /** The uploaded file: its name, media type and size in bytes. */
  file_name: string
  content_type: string
  file_size: number
}

/** A CV with its text as Markdown, which job applications are written from. */
export interface ResumeDetail extends Resume {
  content: string
}
