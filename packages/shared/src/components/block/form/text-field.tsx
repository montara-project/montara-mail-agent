import type { VariantProps } from 'class-variance-authority'
import type { ChangeEvent } from 'react'

import { type LucideIcon } from 'lucide-react'

import { useFieldContext, useVisibleFieldErrors } from '../../../hooks/form-context'
import { Field, FieldError, FieldLabel } from '../../ui/field'
import { Input, inputVariants, InputWrapper } from '../../ui/input'

type InputProps = React.ComponentProps<'input'> & VariantProps<typeof inputVariants>

type TextFieldProps = Omit<InputProps, 'onChange'> & {
  label?: string
  onChange?: (value: string) => void
  icon?: LucideIcon
  asterisk?: boolean
}

export default function TextField({
  label,
  placeholder,
  onChange,
  disabled,
  asterisk = false,
  icon: Icon,
  ...props
}: TextFieldProps) {
  const field = useFieldContext<string | number>()
  const errors = useVisibleFieldErrors()

  const isInvalid = !!errors?.length

  return (
    <Field data-invalid={isInvalid}>
      <FieldLabel htmlFor={field.name} className="gap-1">
        {label}
        {asterisk && (
          <span className="text-destructive" aria-hidden>
            *
          </span>
        )}
      </FieldLabel>
      <InputWrapper className="h-10 pointer-coarse:h-11">
        {Icon && <Icon />}
        <Input
          id={field.name}
          name={field.name}
          value={field.state.value}
          onBlur={field.handleBlur}
          onChange={(e: ChangeEvent<HTMLInputElement>) => {
            field.handleChange(e.target.value)
            onChange?.(e.target.value)
          }}
          aria-invalid={isInvalid}
          aria-required={asterisk || undefined}
          placeholder={placeholder}
          variant="lg"
          disabled={disabled}
          {...props}
        />
      </InputWrapper>
      {isInvalid && <FieldError errors={errors} />}
    </Field>
  )
}
