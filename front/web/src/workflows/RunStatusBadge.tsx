import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { RunStatus } from '../api/generated/areaApi.schemas'
import { ArcIcon, CheckIcon, ClockIcon, CrossIcon } from '../components/icons'
import { Badge } from '../components/ui/badge'

// One entry per member of RunStatus: a status the contract adds fails the build here.
// The text always names the status; the colour and the icon only repeat it.
const looks: Record<RunStatus, { variant: 'default' | 'secondary' | 'destructive'; icon: ReactNode }> = {
  queued: { variant: 'secondary', icon: <ClockIcon /> },
  running: { variant: 'secondary', icon: <ArcIcon /> },
  succeeded: { variant: 'default', icon: <CheckIcon /> },
  failed: { variant: 'destructive', icon: <CrossIcon /> },
}

/** The status of a run, in words, with its colour and icon. */
export function RunStatusBadge({ status }: { status: RunStatus }) {
  const { t } = useTranslation()
  const { variant, icon } = looks[status]
  return (
    <Badge variant={variant}>
      {icon}
      {t(`runs.status.${status}`)}
    </Badge>
  )
}
