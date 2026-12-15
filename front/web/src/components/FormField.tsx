import { useId, type ComponentProps, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

/** What ties a control to its label and its message. */
export interface FieldWiring {
  id: string
  'aria-invalid': boolean
  'aria-describedby': string | undefined
}

type FormFieldProps = ComponentProps<'input'> & {
  label: string
  /** The rule of the field, shown until an error replaces it. */
  hint?: ReactNode
  /** A translation key, from the client's check or the server's answer. */
  errorKey?: string
  /** An error already written out, when no translation key says it. */
  error?: ReactNode
  /** What goes under the field, such as a button that fills it. */
  children?: ReactNode
  /** Another control than a text input, such as a `<select>`, wired as the input would be. */
  control?: (wiring: FieldWiring) => ReactNode
}

/** A labelled input whose hint and error are announced with it. */
export function FormField({ label, hint, errorKey, error, children, control, ...input }: FormFieldProps) {
  const { t } = useTranslation()
  const id = useId()
  const messageId = `${id}-message`
  const failed = errorKey !== undefined || error !== undefined
  const message = errorKey === undefined ? (error ?? hint) : t(errorKey)
  const wiring: FieldWiring = {
    id,
    'aria-invalid': failed,
    'aria-describedby': message === undefined ? undefined : messageId,
  }

  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{label}</Label>
      {control === undefined ? <Input {...wiring} {...input} /> : control(wiring)}
      {message !== undefined && (
        <p
          id={messageId}
          className={failed ? 'text-sm text-destructive' : 'text-xs text-muted-foreground'}
        >
          {message}
        </p>
      )}
      {children}
    </div>
  )
}
