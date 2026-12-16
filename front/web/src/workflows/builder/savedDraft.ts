import { isObject } from '../../lib/isObject'
import type { Draft } from './draft'

const KEY = 'area.builder.draft'

/** What the builder keeps while the user connects a service, in this tab only. */
interface Saved {
  /** The builder's own path, where the user comes back. */
  path: string
  /** The service being connected: only its return brings the user back. */
  service: string
  draft: Draft
}

// Only a path of the builder is followed, so the stored value can never send
// the user elsewhere.
const builderPath = /^\/workflows\/(new|[A-Za-z0-9-]+\/edit)$/

const isStep = (value: unknown): value is Record<string, unknown> =>
  isObject(value) &&
  typeof value.id === 'string' &&
  typeof value.type === 'string' &&
  (value.params === undefined || isObject(value.params))
const isSteps = (value: unknown) => Array.isArray(value) && value.every(isStep)

// The value may come from another version of the client: a draft the builder
// cannot draw is not taken back.
const isDraft = (value: unknown) =>
  isObject(value) &&
  typeof value.name === 'string' &&
  (value.trigger === undefined || isStep(value.trigger)) &&
  isSteps(value.reactions) &&
  (value.condition === undefined ||
    (isStep(value.condition) && isSteps(value.condition.then) && isSteps(value.condition.else)))

const read = (): Saved | undefined => {
  let value: unknown
  try {
    value = JSON.parse(sessionStorage.getItem(KEY) ?? 'null')
  } catch {
    return undefined
  }
  if (
    !isObject(value) ||
    typeof value.path !== 'string' ||
    !builderPath.test(value.path) ||
    typeof value.service !== 'string' ||
    !isDraft(value.draft)
  ) {
    return undefined
  }
  return value as unknown as Saved
}

/** Keeps the draft of the builder at `path` before leaving for `service`'s consent page. */
export const keepDraft = (path: string, service: string, draft: Draft) =>
  sessionStorage.setItem(KEY, JSON.stringify({ path, service, draft } satisfies Saved))

/**
 * Where the services page sends back a user who comes back from connecting
 * `service`: the builder that kept a draft before leaving, or undefined.
 */
export const returnPathFor = (service: string | null): string | undefined => {
  const saved = read()
  return saved !== undefined && saved.service === service ? saved.path : undefined
}

/** The draft kept for the builder at `path`, if any. */
export const draftFor = (path: string): Draft | undefined => {
  const saved = read()
  return saved?.path === path ? saved.draft : undefined
}

/** Forgets the kept draft once the builder holds it again. */
export const forgetDraft = () => sessionStorage.removeItem(KEY)
