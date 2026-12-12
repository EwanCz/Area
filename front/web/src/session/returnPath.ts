/** Where a user goes after logging in when nothing safer was asked. */
export const homePath = '/workflows'

/**
 * The path the login page sends the user back to. Only a path of this client
 * is followed: `//host` and `/\host` are read by browsers as another site.
 */
export const safeReturnPath = (from: unknown): string =>
  typeof from === 'string' && from.startsWith('/') && !from.startsWith('//') && !from.startsWith('/\\')
    ? from
    : homePath
