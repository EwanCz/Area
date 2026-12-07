import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/problem'

// A code is looked up as one key segment: a dot or a colon would let a
// server-sent string walk the translation tree or switch namespace.
const translatableCode = /^[A-Za-z0-9_]+$/

const describe = (error: unknown, t: TFunction, exists: (key: string) => boolean): string => {
  if (error instanceof ApiError) {
    const { code } = error.problem
    if (code !== undefined && translatableCode.test(code) && exists(`errors.codes.${code}`)) {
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
  return <p role="alert">{describe(error, t, (key) => i18n.exists(key))}</p>
}
