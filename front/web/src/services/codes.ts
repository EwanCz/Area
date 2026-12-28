// The codes back/openapi.yaml lists in prose, so orval generates no enum of
// them: `reason` of Connection, `errorCode` of RunStep, and `error` of the
// callback's Location. They
// become translation keys, so a code outside these lists never does.
const brokenReasons = [
  'connection.refresh_refused',
  'connection.expired',
  'connection.scopes_reduced',
  'connection.token_refused',
  'connection.webhook_deleted',
  'connection.webhook_refused',
]
const stepErrors = [
  'discord.rate_limited',
  'discord.message_refused',
  'discord.outcome_unknown',
  'connection.webhook_deleted',
  'connection.webhook_refused',
]
const connectErrors = ['connection.state_invalid', 'connection.consent_refused', 'connection.scopes_missing']

const keyOf = (code: string | undefined, known: string[], fallback: string) =>
  code !== undefined && known.includes(code) ? code.replace('connection.', '') : fallback

/** The translation key of the reason a connection is broken. */
export const brokenKey = (reason: string | undefined) =>
  `services.broken.${keyOf(reason, brokenReasons, 'other')}`

/** The translation key of the error the provider's callback came back with. */
export const connectErrorKey = (error: string) => `services.connectError.${keyOf(error, connectErrors, 'failed')}`

/** The translation key of why a step failed, or undefined for a code the client does not know: the step then shows the server's English text. */
export const stepErrorKey = (code: string | undefined) =>
  code !== undefined && stepErrors.includes(code) ? `runs.errors.${code}` : undefined
