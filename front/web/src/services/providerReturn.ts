import type { AboutService, Connection } from '../api/generated/areaApi.schemas'
import { connectErrorKey } from './codes'
import { connectionOf } from './connect'

/** What the provider's callback said, read from the address it sent the browser back to. */
export interface ProviderReturn {
  /** The service it connected, once the server lists its connection as working. */
  connected?: string
  /** The service it failed to connect, with the translation key of why. */
  failed?: { name: string; reasonKey: string }
}

/**
 * The address is the provider's callback's, or anyone's: it names a service
 * only if the server lists it, and says "connected" only if it is.
 */
export function providerReturn(
  params: URLSearchParams,
  services: AboutService[] | undefined,
  connections: Connection[] | undefined,
): ProviderReturn {
  const returned = services?.find((s) => s.id === params.get('service'))
  if (returned === undefined) {
    return {}
  }
  const error = params.get('error')
  if (error !== null) {
    return { failed: { name: returned.name, reasonKey: connectErrorKey(error) } }
  }
  return connectionOf(connections, returned.id)?.status === 'connected' ? { connected: returned.name } : {}
}
