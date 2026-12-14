import { useId, type ComponentProps } from 'react'
import { useTranslation } from 'react-i18next'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

type FormFieldProps = ComponentProps<'input'> & {
  label: string
  /** The rule of the field, shown until an error replaces it. */
  hint?: string
  /** A translation key, from the client's check or the server's answer. */
  errorKey?: string
}

/** A labelled input whose hint and error are announced with it. */
export function FormField({ label, hint, errorKey, ...input }: FormFieldProps) {
  const { t } = useTranslation()
  const id = useId()
  const messageId = `${id}-message`
  const message = errorKey === undefined ? hint : t(errorKey)

  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        aria-invalid={errorKey !== undefined}
        aria-describedby={message === undefined ? undefined : messageId}
        {...input}
      />
      {message !== undefined && (
        <p
          id={messageId}
          className={errorKey === undefined ? 'text-xs text-muted-foreground' : 'text-sm text-destructive'}
        >
          {message}
        </p>
      )}
    </div>
  )
}
