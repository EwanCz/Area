import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'
import { ErrorMessage } from '../components/ErrorMessage'
import { Button } from '../components/ui/button'
import { linkTimes, useResend } from './resend'
import type { SignUpDoneState } from './SignUpPage'

/** Says where the confirmation link went, and sends a new one when it does not come. */
export function SignUpDonePage() {
  const { t } = useTranslation()
  const resend = useResend()
  const email = (useLocation().state as Partial<SignUpDoneState> | null)?.email
  const known = typeof email === 'string'

  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">{t('signupDone.title')}</h1>
      <p className="mt-3 text-sm">{known ? t('signupDone.sent', { email, ...linkTimes }) : t('signupDone.sentAnonymous', linkTimes)}</p>
      <p className="mt-3 text-sm text-muted-foreground">{t('signupDone.noEmail')}</p>
      <div className="mt-5 empty:hidden">
        <ErrorMessage error={resend.failure} />
      </div>
      {known ? (
        <Button
          type="button"
          variant="outline"
          className="mt-5 w-full"
          disabled={resend.sending}
          onClick={() => void resend.send(email)}
        >
          {resend.sending ? t('resend.sending') : t('signupDone.resend')}
        </Button>
      ) : (
        <Button asChild variant="outline" className="mt-5 w-full">
          <Link to="/confirm/resend">{t('signupDone.askNewLink')}</Link>
        </Button>
      )}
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
