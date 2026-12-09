import { zodResolver } from '@hookform/resolvers/zod'
import * as z from 'zod/mini'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { ProblemCode } from '../api/generated/areaApi.schemas'
import { createUser } from '../api/generated/users/users'
import { ApiError } from '../api/problem'
import { ErrorMessage } from '../components/ErrorMessage'
import { FormField } from '../components/FormField'
import { Button } from '../components/ui/button'
import { signUpSchema, type SignUpValues } from './schemas'

export interface SignUpDoneState {
  email: string
}

const fields = z.keyof(signUpSchema).options

/** The field a refusal of the server is about, and what to say under it. */
const fieldError = (
  error: unknown,
): { field: (typeof fields)[number]; messageKey: string } | undefined => {
  if (!(error instanceof ApiError)) {
    return undefined
  }
  switch (error.problem.code) {
    case ProblemCode.CodeUserUsernameTaken:
      return { field: 'username', messageKey: `errors.codes.${error.problem.code}` }
    case ProblemCode.CodeUserEmailTaken:
      return { field: 'email', messageKey: `errors.codes.${error.problem.code}` }
    case ProblemCode.CodeUserInvalid: {
      // The detail of a 422 is English for developers: the rule is shown instead.
      const field = fields.find((name) => name === error.problem.errors?.[0]?.field)
      return field === undefined ? undefined : { field, messageKey: `signup.${field}.rule` }
    }
    default:
      return undefined
  }
}

export function SignUpPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [failure, setFailure] = useState<unknown>()
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<SignUpValues>({
    resolver: zodResolver(signUpSchema),
    defaultValues: { username: '', email: '', password: '' },
  })

  const onSubmit = handleSubmit(async (values) => {
    setFailure(undefined)
    try {
      const user = await createUser(values)
      const state: SignUpDoneState = { email: user.email }
      await navigate('/signup/done', { state })
    } catch (error) {
      const refused = fieldError(error)
      if (refused === undefined) {
        setFailure(error)
      } else {
        setError(refused.field, { message: refused.messageKey }, { shouldFocus: true })
      }
    }
  })

  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">{t('signup.title')}</h1>
      <p className="mt-1 text-sm text-muted-foreground">{t('signup.subtitle')}</p>
      <div className="mt-5 empty:hidden">
        <ErrorMessage error={failure} />
      </div>
      <form className="mt-5 space-y-4" noValidate onSubmit={(event) => void onSubmit(event)}>
        <FormField
          label={t('signup.username.label')}
          hint={t('signup.username.hint')}
          autoComplete="username"
          errorKey={errors.username?.message}
          {...register('username')}
        />
        <FormField
          label={t('signup.email.label')}
          hint={t('signup.email.hint')}
          type="email"
          autoComplete="email"
          errorKey={errors.email?.message}
          {...register('email')}
        />
        <FormField
          label={t('signup.password.label')}
          hint={t('signup.password.hint')}
          type="password"
          autoComplete="new-password"
          errorKey={errors.password?.message}
          {...register('password')}
        />
        <Button type="submit" className="w-full" disabled={isSubmitting}>
          {isSubmitting ? t('signup.submitting') : t('signup.submit')}
        </Button>
      </form>
      <p className="mt-6 text-center text-sm text-muted-foreground">
        {t('signup.haveAccount')}{' '}
        <Link className="font-medium text-foreground underline underline-offset-4" to="/login">
          {t('signup.logInLink')}
        </Link>
      </p>
    </>
  )
}
