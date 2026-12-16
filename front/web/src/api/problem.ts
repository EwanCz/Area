import { isObject } from '../lib/isObject'
import {
  ProblemCode,
  type Problem as ContractProblem,
  type ProblemField,
} from './generated/areaApi.schemas'

/**
 * Problem document (RFC 9457) as the client reads it: the shape of the
 * contract, with every member optional since one of the wrong type is dropped.
 */
export type Problem = Partial<ContractProblem>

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

/** Whether error is an answer of the server whose problem carries code. */
export const hasProblemCode = (error: unknown, code: ProblemCode): error is ApiError =>
  error instanceof ApiError && error.problem.code === code

const contractCodes: ReadonlySet<string> = new Set(Object.values(ProblemCode))

// The code becomes a translation key: only a code the contract lists may
// reach i18next, so a server-sent string cannot walk the translation tree.
const isContractCode = (value: unknown): value is ProblemCode =>
  typeof value === 'string' && contractCodes.has(value)

const stringField = (body: Record<string, unknown>, key: string): string | undefined =>
  typeof body[key] === 'string' ? body[key] : undefined

const readFields = (value: unknown): ProblemField[] | undefined => {
  if (!Array.isArray(value)) {
    return undefined
  }
  return value.flatMap((entry: unknown) => {
    if (!isObject(entry)) {
      return []
    }
    const detail = stringField(entry, 'detail')
    if (detail === undefined) {
      return []
    }
    return [{ field: stringField(entry, 'field'), step: stringField(entry, 'step'), detail }]
  })
}

/**
 * Reads the problem document of an error response. A body that is not JSON, or
 * a member of the wrong type, is dropped rather than trusted: the status alone
 * still identifies the error.
 */
export const readProblem = async (response: Response): Promise<Problem> => {
  let body: unknown
  try {
    body = await response.json()
  } catch {
    return {}
  }
  if (!isObject(body)) {
    return {}
  }
  return {
    type: stringField(body, 'type'),
    title: stringField(body, 'title'),
    status: typeof body.status === 'number' ? body.status : undefined,
    detail: stringField(body, 'detail'),
    code: isContractCode(body.code) ? body.code : undefined,
    errors: readFields(body.errors),
  }
}
