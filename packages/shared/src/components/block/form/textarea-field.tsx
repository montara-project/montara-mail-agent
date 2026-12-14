import type { ChangeEvent } from 'react'

import { useFieldContext, useVisibleFieldErrors } from '../../../hooks/form-context'
import { Field, FieldDescription, FieldError, FieldLabel } from '../../ui/field'
import { Textarea } from '../../ui/textarea'

type TextareaFieldProps = Omit<React.ComponentProps<'textarea'>, 'onChange'> & {
  label?: string
  description?: string
  onChange?: (value: string) => void
  asterisk?: boolean
}

export default function TextareaField({
  label,
  description,
  placeholder,
  onChange,
  disabled,
  asterisk = false,
  ...props
}: TextareaFieldProps) {
  const field = useFieldContext<string>()
  const errors = useVisibleFieldErrors()

  const isInvalid = !!errors?.length

  return (
    <Field data-invalid={isInvalid}>
      <FieldLabel htmlFor={field.name} className="gap-1">
        {label}
        {asterisk && <span className="text-destructive">*</span>}
      </FieldLabel>
      <Textarea
        id={field.name}
        name={field.name}
        value={field.state.value}
        onBlur={field.handleBlur}
        onChange={(e: ChangeEvent<HTMLTextAreaElement>) => {
          field.handleChange(e.target.value)
          onChange?.(e.target.value)
        }}
        aria-invalid={isInvalid}
        placeholder={placeholder}
        disabled={disabled}
        {...props}
      />
      {description && <FieldDescription>{description}</FieldDescription>}
      {isInvalid && <FieldError errors={errors} />}
    </Field>
  )
}
