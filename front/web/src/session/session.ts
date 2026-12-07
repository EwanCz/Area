import { createContext, useContext } from 'react'

export type SessionStatus = 'anonymous' | 'authenticated'

/**
 * Whether a user is logged in. Nothing provides it yet, so every visitor is
 * anonymous; it is filled from `GET /users/me` once the server exposes it.
 */
export const SessionContext = createContext<SessionStatus>('anonymous')

export const useSession = (): SessionStatus => useContext(SessionContext)
