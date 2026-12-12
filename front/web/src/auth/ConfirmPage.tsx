import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { Button } from '../components/ui/button'

/** The page the confirmation link opens; the server cannot confirm an account yet. */
export function ConfirmPage() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const token = params.get('token')

  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">{t('confirm.title')}</h1>
      <p className="mt-3 text-sm">
        {token === null || token === '' ? t('confirm.incomplete') : t('confirm.unavailable')}
      </p>
      <Button asChild variant="outline" className="mt-6 w-full">
        <Link to="/login">{t('auth.toLogin')}</Link>
      </Button>
    </>
  )
}
