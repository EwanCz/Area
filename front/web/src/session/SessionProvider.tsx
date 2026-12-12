import type { ReactNode } from 'react'
import { useGetMe } from '../api/generated/users/users'
import { ApiError } from '../api/problem'
import { SessionContext, type SessionState } from './session'

const isUnauthenticated = (error: unknown) => error instanceof ApiError && error.status === 401

/** Asks the server who the caller is, and shares the answer with every screen. */
export function SessionProvider({ children }: { children: ReactNode }) {
  const { data, error, isLoading, mutate } = useGetMe<unknown>({
    // A 401 is an answer, not a failure: asking again changes nothing.
    swr: { shouldRetryOnError: (err) => !isUnauthenticated(err) },
  })

  let state: SessionState
  // SWR keeps the last user when a refresh fails, so an expired session
  // (401) wins over it; any other failure keeps the user logged in.
  if (isUnauthenticated(error)) {
    state = { status: 'anonymous' }
  } else if (data !== undefined) {
    state = { status: 'authenticated', user: data }
  } else if (isLoading) {
    state = { status: 'loading' }
  } else if (error !== undefined) {
    state = { status: 'unavailable', error, retry: () => void mutate() }
  } else {
    state = { status: 'anonymous' }
  }

  return <SessionContext value={state}>{children}</SessionContext>
}
