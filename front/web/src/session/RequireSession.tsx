import { useTranslation } from 'react-i18next'
import { Navigate, useLocation } from 'react-router'
import { ErrorMessage } from '../components/ErrorMessage'
import { Button } from '../components/ui/button'
import { AppShell } from './AppShell'
import { useSession } from './session'

export interface LoginRedirectState {
  from: string
}

/**
 * Guards routes that require a session. Anonymous visitors are sent to /login
 * with their original path in location state so login can return them there.
 */
export function RequireSession() {
  const { t } = useTranslation()
  const session = useSession()
  const location = useLocation()

  switch (session.status) {
    case 'authenticated':
      return <AppShell user={session.user} />
    case 'anonymous': {
      const state: LoginRedirectState = {
        from: `${location.pathname}${location.search}${location.hash}`,
      }
      return <Navigate to="/login" replace state={state} />
    }
    case 'loading':
      return (
        <main className="grid min-h-svh place-items-center">
          <output>{t('session.loading')}</output>
        </main>
      )
    case 'unavailable':
      return (
        <main className="grid min-h-svh place-items-center px-6">
          <div className="w-full max-w-sm space-y-4">
            <ErrorMessage error={session.error} />
            <Button className="w-full" onClick={session.retry}>
              {t('session.retry')}
            </Button>
          </div>
        </main>
      )
  }
}
