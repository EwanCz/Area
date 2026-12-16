/** Error thrown for every response outside 2xx. */
export class ApiError extends Error {
  readonly status: number
  readonly body: unknown

  constructor(status: number, body: unknown) {
    super(`HTTP ${String(status)}`)
    this.name = 'ApiError'
    this.status = status
    this.body = body
  }
}

let serverAddress = ''

/** Sets the address every request goes to, for example `http://localhost:8080`. */
export const setServerAddress = (address: string): void => {
  serverAddress = address.replace(/\/+$/, '')
}

/**
 * Sends every request of the generated client. The generated paths already
 * start with `/api` (the contract's `servers` is relative), so the server
 * address is put in front of them and nothing in the generated code changes.
 *
 * `credentials: 'include'` asks the platform to send and keep the session
 * cookie. Whether React Native honours it is measured by the prototype.
 */
export const apiFetch = async <T>(url: string, init: RequestInit = {}): Promise<T> => {
  const headers = new Headers(init.headers)
  if (!headers.has('Accept')) {
    headers.set('Accept', 'application/json')
  }
  const response = await fetch(serverAddress + url, { ...init, headers, credentials: 'include' })
  if (!response.ok) {
    const body: unknown = await response.json().catch(() => undefined)
    throw new ApiError(response.status, body)
  }
  if (response.status === 204) {
    return undefined as T
  }
  return (await response.json()) as T
}
