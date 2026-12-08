import { useTranslation } from 'react-i18next'

export type PageTitleKey =
  | 'pages.login.title'
  | 'pages.signup.title'
  | 'pages.services.title'
  | 'pages.workflows.title'
  | 'pages.notFound.title'

/** Minimal screen placeholder until the dedicated screen issues replace each route. */
export function PlaceholderPage({ titleKey }: { titleKey: PageTitleKey }) {
  const { t } = useTranslation()
  return (
    <main>
      <h1>{t(titleKey)}</h1>
    </main>
  )
}
