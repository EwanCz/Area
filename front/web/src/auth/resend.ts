import { useState } from 'react'
import { sendConfirmationEmail } from '../api/generated/users/users'

/** How long a confirmation link works: `users.ConfirmationLifetime` of the server. */
export const linkLifetime = { minutes: 15 }

/**
 * Asks the server for a new confirmation link. The server answers the same
 * whether it sends one or not, so `sent` only says the request was taken.
 */
export function useResend() {
  const [sent, setSent] = useState(false)
  const [sending, setSending] = useState(false)
  const [failure, setFailure] = useState<unknown>()

  const send = async (email: string) => {
    setSending(true)
    setSent(false)
    setFailure(undefined)
    try {
      await sendConfirmationEmail({ email })
      setSent(true)
    } catch (error) {
      setFailure(error)
    } finally {
      setSending(false)
    }
  }

  return { send, sent, sending, failure }
}
