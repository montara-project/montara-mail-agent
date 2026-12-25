import type {
  AxiosDeleteResponse,
  AxiosItemResponse,
  AxiosListResponse,
} from '@montara-mail/shared/types/api'
import type { AxiosResponse } from 'axios'

import type { ResumeDto } from '../../dtos/settings/resume/schema'
import type { Models } from '../../models'

export type ResumeResources = {
  /** The user's CVs without their text, most recent first. */
  list: () => Promise<AxiosListResponse<Models.Resume>>
  get: (id: string) => Promise<AxiosItemResponse<Models.ResumeDetail>>
  /** Uploads a PDF or DOCX, which the API converts to Markdown. */
  create: (file: File) => Promise<AxiosItemResponse<Models.ResumeDetail>>
  update: (id: string, body: ResumeDto) => Promise<AxiosItemResponse<Models.ResumeDetail>>
  delete: (id: string) => Promise<AxiosDeleteResponse>
  /** The file as it was uploaded. */
  file: (id: string) => Promise<AxiosResponse<Blob>>
}
