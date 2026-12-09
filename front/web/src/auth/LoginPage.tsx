import { zodResolver } from '@hookform/resolvers/zod'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { ProblemCode } from '../api/generated/areaApi.schemas'
import { createSession } from '../api/generated/sessions/sessions'
import { ApiError } from '../api/problem'
import { ErrorMessage } from '../components/ErrorMessage'
import { FormField } from '../components/FormField'
import { Button } from '../components/ui/button'
import { useSessionChange } from '../session/session'
import { logInSchema, type LogInValues } from './schemas'

const isUnconfirmed = (error: unknown) =>
  error instanceof ApiError && error.problem.code === ProblemCode.CodeAuthAccountUnconfirmed

export function LoginPage() {
  const { t } = useTranslation()
  const session = useSessionChange()
  const [failure, setFailure] = useState<unknown>()
  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<LogInValues>({
    resolver: zodResolver(logInSchema),
    defaultValues: { username: '', password: '' },
  })

  const onSubmit = handleSubmit(async (values) => {
    setFailure(undefined)
    try {
      const opened = await createSession(values)
      // GuestOnly then sends the user back where they came from.
      await session.opened(opened.user)
    } catch (error) {
      setFailure(error)
    }
  })

  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">{t('login.title')}</h1>
      <p className="mt-1 text-sm text-muted-foreground">{t('login.subtitle')}</p>
      <div className="mt-5 space-y-2 empty:hidden">
        <ErrorMessage error={failure} />
        {isUnconfirmed(failure) && (
          <Link className="text-sm font-medium underline underline-offset-4" to="/signup/done">
            {t('login.unconfirmedHelp')}
          </Link>
        )}
      </div>
      <form className="mt-5 space-y-4" noValidate onSubmit={(event) => void onSubmit(event)}>
        <FormField
          label={t('login.username.label')}
          autoComplete="username"
          errorKey={errors.username?.message}
          {...register('username')}
        />
        <FormField
          label={t('login.password.label')}
          type="password"
          autoComplete="current-password"
          errorKey={errors.password?.message}
          {...register('password')}
        />
        <Button type="submit" className="w-full" disabled={isSubmitting}>
          {isSubmitting ? t('login.submitting') : t('login.submit')}
        </Button>
      </form>
      <p className="mt-6 text-center text-sm text-muted-foreground">
        {t('login.noAccount')}{' '}
        <Link className="font-medium text-foreground underline underline-offset-4" to="/signup">
          {t('login.signUpLink')}
        </Link>
      </p>
    </>
  )
}
