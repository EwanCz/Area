import i18n from '../i18n'
import { ApiError, readProblem } from './problem'

/**
 * Sends every request of the generated client. A response outside 2xx is
 * thrown as an ApiError carrying its problem document, so SWR exposes it as
 * `error` instead of handing it to the screen as data. Each request names the
 * language of the screen in Accept-Language, which the server writes its
 * emails in, rather than the language of the browser.
 */
export const apiFetch = async <T>(url: string, init: RequestInit = {}): Promise<T> => {
  const headers = new Headers(init.headers)
  if (!headers.has('Accept')) {
    headers.set('Accept', 'application/json')
  }
  if (!headers.has('Accept-Language')) {
    headers.set('Accept-Language', i18n.language)
  }
  const response = await fetch(url, { ...init, headers })
  if (!response.ok) {
    throw new ApiError(response.status, await readProblem(response))
  }
  // 204, and a 202 that only says the request was taken, carry no body.
  const body = await response.text()
  return (body === '' ? undefined : JSON.parse(body)) as T
}
