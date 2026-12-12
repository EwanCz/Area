import { createContext, useContext } from 'react'
import { useSWRConfig } from 'swr'
import type { User } from '../api/generated/areaApi.schemas'
import { getGetMeKey } from '../api/generated/users/users'

/**
 * What the client knows of the session, from `GET /users/me`. `unavailable`
 * means the server could not answer: the user is neither logged in nor out.
 */
export type SessionState =
  | { status: 'loading' }
  | { status: 'anonymous' }
  | { status: 'authenticated'; user: User }
  | { status: 'unavailable'; error: unknown; retry: () => void }

export const SessionContext = createContext<SessionState>({ status: 'anonymous' })

export const useSession = (): SessionState => useContext(SessionContext)

/**
 * Tells the session what the server just answered, so no screen asks
 * `GET /users/me` again: `opened` after a login, `ended` after a logout.
 */
export function useSessionChange() {
  const { mutate } = useSWRConfig()
  return {
    opened: (user: User) => mutate(getGetMeKey(), user, { revalidate: false }),
    ended: () => mutate(getGetMeKey(), undefined, { revalidate: false }),
  }
}
