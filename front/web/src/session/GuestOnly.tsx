import { Navigate, Outlet, useLocation } from 'react-router'
import type { LoginRedirectState } from './RequireSession'
import { safeReturnPath } from './returnPath'
import { useSession } from './session'

/**
 * Wraps the screens only a logged-out visitor needs (login, sign-up). Once
 * logged in, the user goes back to the page RequireSession sent them from.
 */
export function GuestOnly() {
  const session = useSession()
  const location = useLocation()

  if (session.status === 'authenticated') {
    const { from } = (location.state ?? {}) as Partial<LoginRedirectState>
    return <Navigate to={safeReturnPath(from)} replace />
  }
  return <Outlet />
}
