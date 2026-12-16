import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/problem'
import { Alert } from './Alert'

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
 * `title` or `detail`. `prefix` says what failed, before why.
 */
export function ErrorMessage({ error, prefix }: { error: unknown; prefix?: string }) {
  const { t, i18n } = useTranslation()
  if (error === undefined || error === null) {
    return null
  }
  return (
    <Alert>
      {prefix !== undefined && `${prefix} `}
      {describe(error, t, (key) => i18n.exists(key))}
    </Alert>
  )
}
