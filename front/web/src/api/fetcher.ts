import { ApiError, readProblem } from './problem'

/**
 * Sends every request of the generated client. A response outside 2xx is
 * thrown as an ApiError carrying its problem document, so SWR exposes it as
 * `error` instead of handing it to the screen as data.
 */
export const apiFetch = async <T>(url: string, init: RequestInit = {}): Promise<T> => {
  const headers = new Headers(init.headers)
  if (!headers.has('Accept')) {
    headers.set('Accept', 'application/json')
  }
  const response = await fetch(url, { ...init, headers })
  if (!response.ok) {
    throw new ApiError(response.status, await readProblem(response))
  }
  if (response.status === 204) {
    return undefined as T
  }
  return (await response.json()) as T
}
