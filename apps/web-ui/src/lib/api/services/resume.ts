import type { ResumeResources } from './types/resume'

import { api } from '../client-fetch'

const path = '/v1/me/resumes'

const resources = (): ResumeResources => ({
  list: () => api.get(path),
  get: (id) => api.get(`${path}/${id}`),
  create: (file) => {
    const form = new FormData()
    form.append('file', file)
    return api.post(path, form)
  },
  update: (id, body) => api.put(`${path}/${id}`, body),
  delete: (id) => api.delete(`${path}/${id}`),
  file: (id) => api.get(`${path}/${id}/file`, { responseType: 'blob' }),
})

export const resumeServices = resources()
