import { Navigate, Outlet, useLocation } from 'react-router'
import { useSession } from './session'

export interface LoginRedirectState {
  from: string
}

/**
 * Guards routes that require a session. Anonymous visitors are sent to /login
 * with their original path in location state so login can return them there.
 */
export function RequireSession() {
  const session = useSession()
  const location = useLocation()

  if (session !== 'authenticated') {
    const state: LoginRedirectState = {
      from: `${location.pathname}${location.search}${location.hash}`,
    }
    return <Navigate to="/login" replace state={state} />
  }

  return <Outlet />
}
