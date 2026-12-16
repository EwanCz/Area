import { useTranslation } from 'react-i18next'

/** The screen of an address nothing serves. */
export function NotFoundPage() {
  const { t } = useTranslation()
  return (
    <main>
      <h1 className="text-2xl font-semibold tracking-tight">{t('pages.notFound.title')}</h1>
    </main>
  )
}
