/** Whether an untrusted value, such as parsed JSON, is a plain object whose members can be read. */
export const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)
