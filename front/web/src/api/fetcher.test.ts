import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiFetch } from './fetcher'
import { getHealth } from './generated/health/health'
import { ApiError, readProblem } from './problem'

describe('readProblem', () => {
  it('parses an RFC 9457 problem document with the code extension', async () => {
    const response = new Response(
      JSON.stringify({
        type: 'https://area.example/problems/unauthorized',
        title: 'Unauthorized',
        status: 401,
        detail: 'Session expired',
        code: 'AUTH_SESSION_EXPIRED',
      }),
      { status: 401, headers: { 'Content-Type': 'application/problem+json' } },
    )

    await expect(readProblem(response)).resolves.toEqual({
      type: 'https://area.example/problems/unauthorized',
      title: 'Unauthorized',
      status: 401,
      detail: 'Session expired',
      code: 'AUTH_SESSION_EXPIRED',
    })
  })

  it('returns an empty problem when the body is not JSON', async () => {
    const response = new Response('<html>502 Bad Gateway</html>', {
      status: 502,
      headers: { 'Content-Type': 'text/html' },
    })

    await expect(readProblem(response)).resolves.toEqual({})
  })

  it('returns an empty problem when the JSON body is not an object', async () => {
    const arrayResponse = new Response(JSON.stringify(['error']), { status: 400 })
    const nullResponse = new Response('null', { status: 400 })

    await expect(readProblem(arrayResponse)).resolves.toEqual({})
    await expect(readProblem(nullResponse)).resolves.toEqual({})
  })

  it('drops fields with unexpected types', async () => {
    const response = new Response(
      JSON.stringify({
        type: 123,
        title: null,
        status: '422',
        detail: ['not a string'],
        code: 42,
      }),
      { status: 422 },
    )

    await expect(readProblem(response)).resolves.toEqual({
      type: undefined,
      title: undefined,
      status: undefined,
      detail: undefined,
      code: undefined,
    })
  })
})

describe('apiFetch and generated client', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('calls GET /api/health through the generated client and returns the typed body', async () => {
    const fetchMock = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValue(new Response(JSON.stringify({ status: 'pass' }), { status: 200 }))

    const result = await getHealth()

    expect(result).toEqual({ status: 'pass' })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/health')
    expect(init?.method).toBe('GET')
    expect(new Headers(init?.headers).get('Accept')).toBe('application/json')
  })

  it('preserves a caller-supplied Accept header', async () => {
    const fetchMock = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValue(new Response(JSON.stringify({ ok: true }), { status: 200 }))

    await apiFetch('/api/example', { headers: { Accept: 'application/vnd.area+json' } })

    const [, init] = fetchMock.mock.calls[0]
    expect(new Headers(init?.headers).get('Accept')).toBe('application/vnd.area+json')
  })

  it('returns undefined on 204 No Content without parsing a body', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(null, { status: 204 }))

    await expect(apiFetch('/api/workflows/1', { method: 'DELETE' })).resolves.toBeUndefined()
  })

  it('throws an ApiError carrying the problem document on non-2xx responses', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          title: 'Service Unavailable',
          status: 503,
          code: 'DEPENDENCY_DOWN',
        }),
        { status: 503, headers: { 'Content-Type': 'application/problem+json' } },
      ),
    )

    const caught = await getHealth().catch((err: unknown) => err)

    expect(caught).toBeInstanceOf(ApiError)
    const apiError = caught as ApiError
    expect(apiError.status).toBe(503)
    expect(apiError.problem).toEqual({
      type: undefined,
      title: 'Service Unavailable',
      status: 503,
      detail: undefined,
      code: 'DEPENDENCY_DOWN',
    })
  })

  it('propagates a TypeError when the network request fails', async () => {
    vi.spyOn(globalThis, 'fetch').mockRejectedValue(new TypeError('Failed to fetch'))

    await expect(getHealth()).rejects.toThrow(TypeError)
  })
})
