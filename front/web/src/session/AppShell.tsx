import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Outlet, useNavigate } from 'react-router'
import { deleteSession } from '../api/generated/sessions/sessions'
import { ErrorMessage } from '../components/ErrorMessage'
import { Button } from '../components/ui/button'
import type { User } from '../api/generated/areaApi.schemas'
import { useSessionChange } from './session'

/** The frame of every page of a logged-in user: who is logged in, and logging out. */
export function AppShell({ user }: { user: User }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const session = useSessionChange()
  const [failure, setFailure] = useState<unknown>()
  const [leaving, setLeaving] = useState(false)

  const logOut = async () => {
    setFailure(undefined)
    setLeaving(true)
    try {
      await deleteSession()
      await session.ended()
      await navigate('/login', { replace: true })
    } catch (error) {
      // The server kept the session: the user stays logged in and sees why.
      setFailure(error)
      setLeaving(false)
    }
  }

  return (
    <div className="min-h-svh">
      <header className="flex h-14 items-center justify-between gap-4 border-b px-6">
        <span className="text-lg font-bold tracking-tight">AREA</span>
        <div className="flex min-w-0 items-center gap-4">
          <span className="min-w-0 text-right text-sm wrap-anywhere">{t('shell.loggedInAs', { username: user.username })}</span>
          <Button variant="outline" size="sm" disabled={leaving} onClick={() => void logOut()}>
            {leaving ? t('shell.loggingOut') : t('shell.logOut')}
          </Button>
        </div>
      </header>
      {failure !== undefined && (
        <div className="px-6 pt-4">
          <ErrorMessage error={failure} />
        </div>
      )}
      <div className="p-6">
        <Outlet />
      </div>
    </div>
  )
}
