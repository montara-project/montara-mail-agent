import { requiredString } from '@montara-mail/shared/lib/validation'
import z from 'zod'

export const SignInSchema = z.object({
  email: requiredString('email').email('The email must be a valid address.'),
  password: requiredString('password'),
})

export type SignInDto = z.infer<typeof SignInSchema>

export const TOTPVerifySchema = z.object({
  code: requiredString('code'),
  trust: z.boolean(),
})

export type TOTPVerifyDto = z.infer<typeof TOTPVerifySchema>
