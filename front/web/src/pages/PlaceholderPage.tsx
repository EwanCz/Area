import { useTranslation } from 'react-i18next'

export type PageTitleKey = 'pages.builder.title' | 'pages.notFound.title'
export type PageBodyKey = 'pages.builder.unavailable'

/** Minimal screen placeholder until the dedicated screen issues replace each route; `bodyKey` says why it is empty. */
export function PlaceholderPage({ titleKey, bodyKey }: { titleKey: PageTitleKey; bodyKey?: PageBodyKey }) {
  const { t } = useTranslation()
  return (
    <main>
      <h1 className="text-2xl font-semibold tracking-tight">{t(titleKey)}</h1>
      {bodyKey !== undefined && <p className="mt-2 text-sm">{t(bodyKey)}</p>}
    </main>
  )
}
