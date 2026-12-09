import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/problem'

const describe = (error: unknown, t: TFunction, exists: (key: string) => boolean): string => {
  if (error instanceof ApiError) {
    const { code } = error.problem
    if (code !== undefined && exists(`errors.codes.${code}`)) {
      return t(`errors.codes.${code}`)
    }
    return t('errors.status', { status: error.status })
  }
  // fetch rejects with a TypeError when the request never got an answer.
  if (error instanceof TypeError) {
    return t('errors.network')
  }
  return t('errors.unexpected')
}

/**
 * The one place a server error reaches the screen: the message comes from the
 * `code` of its problem document, translated, never from the server's English
 * `title` or `detail`.
 */
export function ErrorMessage({ error }: { error: unknown }) {
  const { t, i18n } = useTranslation()
  if (error === undefined || error === null) {
    return null
  }
  return (
    <p
      role="alert"
      className="rounded-md border border-destructive/50 bg-destructive/10 px-3 py-2 text-sm"
    >
      {describe(error, t, (key) => i18n.exists(key))}
    </p>
  )
}
