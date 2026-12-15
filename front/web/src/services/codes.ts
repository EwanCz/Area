// The codes back/openapi.yaml lists in prose, so orval generates no enum of
// them: `reason` of Connection, and `error` of the callback's Location. They
// become translation keys, so a code outside these lists never does.
const brokenReasons = ['connection.refresh_refused', 'connection.expired', 'connection.scopes_reduced', 'connection.token_refused']
const connectErrors = ['connection.state_invalid', 'connection.consent_refused', 'connection.scopes_missing']

const keyOf = (code: string | undefined, known: string[], fallback: string) =>
  code !== undefined && known.includes(code) ? code.replace('connection.', '') : fallback

/** The translation key of the reason a connection is broken. */
export const brokenKey = (reason: string | undefined) =>
  `services.broken.${keyOf(reason, brokenReasons, 'other')}`

/** The translation key of the error the provider's callback came back with. */
export const connectErrorKey = (error: string) => `services.connectError.${keyOf(error, connectErrors, 'failed')}`
