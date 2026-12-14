import { useTranslation } from 'react-i18next'
import { Button } from '../components/ui/button'

/**
 * The screen of a signed-in page that failed to render, such as the builder
 * whose module no longer exists after a deployment: inside the application,
 * in the user's words, with the way to try again.
 */
export function RouteErrorPage() {
  const { t } = useTranslation()
  return (
    <main className="space-y-4">
      <h1 className="text-2xl font-semibold tracking-tight">{t('pages.routeError.title')}</h1>
      <p className="text-sm">{t('pages.routeError.body')}</p>
      <Button onClick={() => window.location.reload()}>{t('pages.routeError.reload')}</Button>
    </main>
  )
}
