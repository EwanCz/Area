import { render } from '@testing-library/react'
import { createMemoryRouter, type InitialEntry } from 'react-router'
import { vi } from 'vitest'
import { App } from '../App'
import { routes } from '../router'

// A cache per test; a retry within milliseconds, so a test sees it happen.
const swrConfig = {
  provider: () => new Map(),
  dedupingInterval: 0,
  focusThrottleInterval: 0,
  errorRetryInterval: 10,
}

/** Renders the whole client at one entry, with a cache of its own. */
export function renderApp(entry: InitialEntry) {
  const router = createMemoryRouter(routes, { initialEntries: [entry] })
  render(<App router={router} swr={swrConfig} />)
  return router
}

export const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

/** A problem document as the server answers it (back/openapi.yaml, Problem). */
export const problem = (status: number, code: string, extra: object = {}) =>
  new Response(
    JSON.stringify({ type: `urn:area:problem:${code}`, title: 'Error', status, code, detail: 'English detail', ...extra }),
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  )

/** What `GET /users/me` answers without a session. */
export const anonymous = () => problem(401, 'auth.session_required')

export const user = {
  id: '0193b8f2-3c4d-7e5f-8a9b-0c1d2e3f4a5b',
  username: 'tristan',
  email: 'tristan@example.com',
  confirmed: true,
  createdAt: '2026-12-09T10:00:00Z',
}

type Handler = () => Response | Promise<Response>

const keyOf = (input: RequestInfo | URL, init: RequestInit | undefined) => {
  const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
  return `${init?.method ?? 'GET'} ${url}`
}

/**
 * Answers each `"METHOD /path"` with its handler, and fails the test on a
 * request nobody expected. Returns the spy to read the requests sent.
 */
export function fakeServer(handlers: Record<string, Handler>) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const key = keyOf(input, init)
    const handler = handlers[key]
    if (handler === undefined) {
      throw new Error(`unexpected request ${key}`)
    }
    return handler()
  })
}

/** The requests the spy saw, as `"METHOD /path"`. */
export const requestsOf = (spy: ReturnType<typeof fakeServer>) =>
  spy.mock.calls.map(([input, init]) => keyOf(input, init))

/** The JSON body of the request number `index` the spy saw. */
export const bodyOf = (spy: ReturnType<typeof fakeServer>, index: number): unknown => {
  const body = spy.mock.calls[index]?.[1]?.body
  return typeof body === 'string' ? JSON.parse(body) : undefined
}
