import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { ProblemCode } from '../api/generated/areaApi.schemas'
import { confirmAccount } from '../api/generated/users/users'
import { hasProblemCode } from '../api/problem'
import { ErrorMessage } from '../components/ErrorMessage'
import { Button } from '../components/ui/button'
import { linkLifetime } from './resend'

type Outcome = { state: 'confirming' } | { state: 'confirmed' } | { state: 'refused' } | { state: 'failed'; error: unknown }

/**
 * The page the link of a confirmation email opens. It sends the token once
 * when it opens: the server consumes it, so the second request React's
 * StrictMode would send would be refused and hide that the first confirmed.
 */
export function ConfirmPage() {
  const { t } = useTranslation()
  const token = useSearchParams()[0].get('token') ?? ''
  const [outcome, setOutcome] = useState<Outcome>({ state: 'confirming' })
  const sent = useRef<string>(undefined)

  const confirm = useCallback(() => {
    setOutcome({ state: 'confirming' })
    confirmAccount({ token }).then(
      () => setOutcome({ state: 'confirmed' }),
      (error: unknown) =>
        setOutcome(
          hasProblemCode(error, ProblemCode.CodeConfirmationNotFound) ? { state: 'refused' } : { state: 'failed', error },
        ),
    )
  }, [token])

  useEffect(() => {
    if (token !== '' && sent.current !== token) {
      sent.current = token
      confirm()
    }
  }, [token, confirm])

  if (token === '') {
    return (
      <>
        <h1 className="text-2xl font-semibold tracking-tight">{t('confirm.title')}</h1>
        <p className="mt-3 text-sm">{t('confirm.incomplete')}</p>
        <Button asChild className="mt-6 w-full">
          <Link to="/confirm/resend">{t('confirm.newLink')}</Link>
        </Button>
      </>
    )
  }

  switch (outcome.state) {
    case 'confirmed':
      return (
        <>
          <h1 className="text-2xl font-semibold tracking-tight">{t('confirm.confirmedTitle')}</h1>
          <p className="mt-3 text-sm">{t('confirm.confirmed')}</p>
          <Button asChild className="mt-6 w-full">
            <Link to="/login">{t('login.submit')}</Link>
          </Button>
        </>
      )
    case 'refused':
      return (
        <>
          <h1 className="text-2xl font-semibold tracking-tight">{t('confirm.refusedTitle')}</h1>
          <p className="mt-3 text-sm">{t('confirm.refused', linkLifetime)}</p>
          <Button asChild className="mt-6 w-full">
            <Link to="/confirm/resend">{t('confirm.newLink')}</Link>
          </Button>
          <p className="mt-6 text-center text-sm">
            <Link className="font-medium underline underline-offset-4" to="/login">
              {t('auth.toLogin')}
            </Link>
          </p>
        </>
      )
    case 'failed':
      return (
        <>
          <h1 className="text-2xl font-semibold tracking-tight">{t('confirm.title')}</h1>
          <div className="mt-5">
            <ErrorMessage error={outcome.error} />
          </div>
          <Button type="button" className="mt-6 w-full" onClick={confirm}>
            {t('confirm.retry')}
          </Button>
        </>
      )
    case 'confirming':
      return (
        <>
          <h1 className="text-2xl font-semibold tracking-tight">{t('confirm.title')}</h1>
          <output className="block mt-3 text-sm text-muted-foreground">
            {t('confirm.confirming')}
          </output>
        </>
      )
  }
}
