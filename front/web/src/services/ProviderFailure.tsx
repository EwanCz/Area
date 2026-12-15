import { useTranslation } from 'react-i18next'
import { Alert } from '../components/Alert'
import type { ProviderReturn } from './providerReturn'

/** Why the provider did not connect a service, when its callback says so. */
export function ProviderFailure({ failed }: { failed: ProviderReturn['failed'] }) {
  const { t } = useTranslation()
  if (failed === undefined) {
    return null
  }
  return (
    <Alert>
      {t('services.notConnected', { name: failed.name })} {t(failed.reasonKey)}
    </Alert>
  )
}
