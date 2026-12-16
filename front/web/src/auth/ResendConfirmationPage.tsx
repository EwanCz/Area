import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { ErrorMessage } from '../components/ErrorMessage'
import { FormField } from '../components/FormField'
import { Button } from '../components/ui/button'
import { linkTimes, useResend } from './resend'
import { resendSchema, type ResendValues } from './schemas'

/** Where a user whose link no longer works, or who cannot log in yet, asks for a new one. */
export function ResendConfirmationPage() {
  const { t } = useTranslation()
  const resend = useResend()
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<ResendValues>({ resolver: zodResolver(resendSchema), defaultValues: { email: '' } })

  const onSubmit = handleSubmit((values) => resend.send(values.email))

  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">{t('resend.title')}</h1>
      <p className="mt-1 text-sm text-muted-foreground">{t('resend.subtitle')}</p>
      <div className="mt-5 empty:hidden">
        <ErrorMessage error={resend.failure} />
      </div>
      <form className="mt-5 space-y-4" noValidate onSubmit={(event) => void onSubmit(event)}>
        <FormField
          label={t('resend.email')}
          type="email"
          autoComplete="email"
          errorKey={errors.email?.message}
          {...register('email')}
        />
        <Button type="submit" className="w-full" disabled={resend.sending}>
          {resend.sending ? t('resend.sending') : t('resend.submit')}
        </Button>
      </form>
      <output className="block mt-3 text-sm empty:sr-only">
        {resend.sent ? t('resend.sent', linkTimes) : ''}
      </output>
      <p className="mt-6 text-center text-sm">
        <Link className="font-medium underline underline-offset-4" to="/login">
          {t('auth.toLogin')}
        </Link>
      </p>
    </>
  )
}
