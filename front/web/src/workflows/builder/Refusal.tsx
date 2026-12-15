import { useTranslation } from 'react-i18next'
import type { ProblemField } from '../../api/generated/areaApi.schemas'

/** What the server said of a field, after the translated words that say who refused it. */
export function Refusal({ fields, prefixKey }: { fields: ProblemField[]; prefixKey: string }) {
  const { t } = useTranslation()
  if (fields.length === 0) {
    return undefined
  }
  // The server explains in English only: the screen says so to a screen reader.
  return (
    <>
      {t(prefixKey)} <span lang="en">{fields.map((f) => f.detail).join('; ')}</span>
    </>
  )
}
