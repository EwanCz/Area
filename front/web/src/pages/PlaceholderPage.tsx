import { useTranslation } from 'react-i18next'

export type PageTitleKey =
  | 'pages.services.title'
  | 'pages.workflows.title'
  | 'pages.notFound.title'

/** Minimal screen placeholder until the dedicated screen issues replace each route. */
export function PlaceholderPage({ titleKey }: { titleKey: PageTitleKey }) {
  const { t } = useTranslation()
  return (
    <main>
      <h1 className="text-2xl font-semibold tracking-tight">{t(titleKey)}</h1>
    </main>
  )
}
