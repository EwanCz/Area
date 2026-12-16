import { useState } from 'react'
import { sendConfirmationEmail } from '../api/generated/users/users'

/**
 * The times of the server's confirmation links (`back/internal/users/confirm.go`):
 * a link works `minutes` minutes (`ConfirmationLifetime`), and a new one is sent
 * at most every `seconds` seconds (`confirmationSpacing`).
 */
export const linkTimes = { minutes: 15, seconds: 60 }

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
