import { useEffect, useState } from 'react'
import type { Connection } from '../api/generated/areaApi.schemas'
import { startConnection } from '../api/generated/connections/connections'
import { leaveFor } from './leaveFor'

/** The connection of `service` among those the server lists, if it has one. */
export const connectionOf = (connections: Connection[] | undefined, service: string) =>
  connections?.find((c) => c.service === service)

/**
 * Starts connecting a service: the browser leaves for the provider's consent
 * page, and the server brings it back to `/services?service=<id>[&error=<code>]`.
 * `starting` holds until the browser leaves; `failure` is why it could not.
 */
export function useConnect() {
  const [starting, setStarting] = useState(false)
  const [failure, setFailure] = useState<unknown>()

  // Going back from the provider may show the page as it was left.
  useEffect(() => {
    const shown = () => setStarting(false)
    window.addEventListener('pageshow', shown)
    return () => window.removeEventListener('pageshow', shown)
  }, [])

  /** Resolves to whether the browser is leaving for the provider. */
  const connect = async (service: string): Promise<boolean> => {
    setFailure(undefined)
    setStarting(true)
    try {
      leaveFor((await startConnection({ service })).authorizationUrl)
      return true
    } catch (error) {
      setFailure(error)
      setStarting(false)
      return false
    }
  }

  return { starting, failure, connect, forgetFailure: () => setFailure(undefined) }
}
