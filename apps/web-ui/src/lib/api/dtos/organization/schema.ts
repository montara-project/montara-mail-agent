import { requiredString } from '@montara-mail/shared/lib/validation'
import z from 'zod'

export const OrganizationFormSchema = z.object({
  name: requiredString('name'),
})

export type OrganizationFormDto = z.infer<typeof OrganizationFormSchema>
