/**
 * Problem document (RFC 9457) the server answers on an error, plus the `code`
 * extension the client translates.
 *
 * Written by hand until back/openapi.yaml declares the error schema; it is then
 * replaced by the generated type.
 */
export interface Problem {
  type?: string
  title?: string
  status?: number
  detail?: string
  code?: string
}

/** Error thrown by apiFetch for every response outside 2xx. */
export class ApiError extends Error {
  readonly status: number
  readonly problem: Problem

  constructor(status: number, problem: Problem) {
    super(problem.title ?? `HTTP ${String(status)}`)
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
  }
}

const stringField = (body: Record<string, unknown>, key: string): string | undefined =>
  typeof body[key] === 'string' ? body[key] : undefined

/**
 * Reads the problem document of an error response. A body that is not JSON, or
 * a field of the wrong type, is dropped rather than trusted: the status alone
 * still identifies the error.
 */
export const readProblem = async (response: Response): Promise<Problem> => {
  let body: unknown
  try {
    body = await response.json()
  } catch {
    return {}
  }
  if (typeof body !== 'object' || body === null || Array.isArray(body)) {
    return {}
  }
  const fields = body as Record<string, unknown>
  return {
    type: stringField(fields, 'type'),
    title: stringField(fields, 'title'),
    status: typeof fields.status === 'number' ? fields.status : undefined,
    detail: stringField(fields, 'detail'),
    code: stringField(fields, 'code'),
  }
}
