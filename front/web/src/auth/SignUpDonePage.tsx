import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'
import { Button } from '../components/ui/button'
import type { SignUpDoneState } from './SignUpPage'

// Until confirmation emails exist, this page says so rather than promising one.
export function SignUpDonePage() {
  const { t } = useTranslation()
  const email = (useLocation().state as Partial<SignUpDoneState> | null)?.email

  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">{t('signupDone.title')}</h1>
      <p className="mt-3 text-sm">
        {typeof email === 'string' ? t('signupDone.mustConfirm', { email }) : t('signupDone.mustConfirmAnonymous')}
      </p>
      <p className="mt-3 text-sm">{t('signupDone.noEmailYet')}</p>
      <Button asChild variant="outline" className="mt-6 w-full">
        <Link to="/login">{t('auth.toLogin')}</Link>
      </Button>
    </>
  )
}
