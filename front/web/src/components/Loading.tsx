import { useTranslation } from 'react-i18next'

/** Says that what the screen shows is on its way. */
export function Loading() {
  const { t } = useTranslation()
  return <output className="block text-sm">{t('session.loading')}</output>
}
