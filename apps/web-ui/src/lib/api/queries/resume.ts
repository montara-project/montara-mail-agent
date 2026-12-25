import { mutationOptions, queryOptions } from '@tanstack/react-query'

import { getQueryClient } from '@/lib/providers/react-query'

import type { ResumeDto } from '../dtos/settings/resume/schema'

import { services } from '../services'

const RESUME_QUERY_KEY = 'resumes'

const invalidate = () => getQueryClient().invalidateQueries({ queryKey: [RESUME_QUERY_KEY] })

const list = () =>
  queryOptions({
    queryKey: [RESUME_QUERY_KEY, 'list'],
    queryFn: async () => {
      const res = await services.resumes.list()
      return res.data.data
    },
  })

const detail = (id: string) =>
  queryOptions({
    queryKey: [RESUME_QUERY_KEY, 'detail', id],
    queryFn: async () => {
      const res = await services.resumes.get(id)
      return res.data.data
    },
  })

/** The uploaded file under its own name, ready to attach or save. */
const fetchFile = async (id: string) => {
  const [resume, file] = await Promise.all([services.resumes.get(id), services.resumes.file(id)])
  const { file_name, content_type } = resume.data.data
  return new File([file.data], file_name, { type: content_type })
}

/** Loaded once per use and dropped after it: a file never changes, and it is large. */
const file = (id?: string | null) =>
  queryOptions({
    queryKey: [RESUME_QUERY_KEY, 'file', id],
    queryFn: () => fetchFile(id!),
    enabled: !!id,
    staleTime: Infinity,
    gcTime: 0,
    retry: 1,
  })

const download = () => mutationOptions({ mutationFn: fetchFile })

const create = () =>
  mutationOptions({
    mutationFn: async (upload: File) => {
      const res = await services.resumes.create(upload)
      return res.data.data
    },
    onSuccess: invalidate,
  })

const update = () =>
  mutationOptions({
    mutationFn: async ({ id, body }: { id: string; body: ResumeDto }) => {
      const res = await services.resumes.update(id, body)
      return res.data.data
    },
    onSuccess: invalidate,
  })

const remove = () =>
  mutationOptions({
    mutationFn: async (id: string) => {
      const res = await services.resumes.delete(id)
      return res.data
    },
    // Only the list: the deleted CV's own queries would answer 404.
    onSuccess: () => getQueryClient().invalidateQueries({ queryKey: list().queryKey }),
  })

export const resumeQueries = {
  list,
  detail,
  file,
  download,
  create,
  update,
  delete: remove,
} as const
