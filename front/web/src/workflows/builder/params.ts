import type { AboutParamType } from '../../api/generated/areaApi.schemas'

const hasReference = (text: string) => text.includes('{{')

const asNumber = (text: string): number | undefined => {
  const trimmed = text.trim()
  const n = Number(trimmed)
  return trimmed !== '' && Number.isFinite(n) ? n : undefined
}

const asBoolean = (text: string): boolean | undefined => (text === 'true' ? true : text === 'false' ? false : undefined)

/**
 * The value saved for what the user typed in a parameter of type `type`: an
 * empty field takes the parameter out; a number or a boolean typed for a
 * parameter that takes one is sent as such; anything else, a `{{ }}`
 * reference included, as text, which the server accepts for every type and
 * resolves when the run starts.
 */
export function valueOf(type: AboutParamType | undefined, text: string): unknown {
  if (text === '') {
    return undefined
  }
  if (hasReference(text)) {
    return text
  }
  switch (type) {
    case 'number':
      return asNumber(text) ?? text
    case 'boolean':
      return asBoolean(text) ?? text
    case 'any':
      return asNumber(text) ?? asBoolean(text) ?? text
    default:
      return text
  }
}

/** The text a stored value shows in its field. */
export function textOf(value: unknown): string {
  switch (typeof value) {
    case 'undefined':
      return ''
    case 'string':
      return value
    case 'number':
    case 'boolean':
      return String(value)
    default:
      return JSON.stringify(value)
  }
}
