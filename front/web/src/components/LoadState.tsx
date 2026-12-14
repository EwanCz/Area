import { useTranslation } from 'react-i18next'
import { ErrorMessage } from './ErrorMessage'
import { Button } from './ui/button'

/** What a screen shows until its data arrives: that it is loading, or why it could not load and a way to ask again. */
export function LoadState({ error, retry }: { error: unknown; retry: () => void }) {
  const { t } = useTranslation()
  if (error === undefined) {
    return <output className="block text-sm">{t('session.loading')}</output>
  }
  return (
    <div className="max-w-sm space-y-4">
      <ErrorMessage error={error} />
      <Button onClick={retry}>{t('session.retry')}</Button>
    </div>
  )
}
