import { useRef } from 'react'
import { useTranslation } from 'react-i18next'
import type { AboutService, Connection } from '../api/generated/areaApi.schemas'
import { Button } from '../components/ui/button'
import { cn } from '../lib/utils'
import { brokenKey } from './codes'
import { DisconnectDialog } from './DisconnectDialog'

const badgeStyles = {
  connected: 'bg-primary text-primary-foreground',
  broken: 'border-destructive text-destructive',
  none: 'bg-secondary text-secondary-foreground',
}

interface Props {
  service: AboutService
  connection: Connection | undefined
  /** A connection is being started: no other may be. */
  starting: boolean
  connect: () => void
  disconnect: () => Promise<void>
}

/** One service: whether the user connected it, and what they can do about it. */
export function ServiceCard({ service, connection, starting, connect, disconnect }: Props) {
  const { t, i18n } = useTranslation()
  const heading = useRef<HTMLHeadingElement>(null)
  const { name } = service
  const status = connection?.status ?? 'none'

  return (
    <li className="flex flex-col gap-3 rounded-lg border p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 ref={heading} tabIndex={-1} className="font-semibold">
          {name}
        </h2>
        <span className={cn('rounded-md border border-transparent px-2 py-0.5 text-xs font-medium', badgeStyles[status])}>
          {t(`services.status.${status}`)}
        </span>
      </div>
      <p className="text-sm text-muted-foreground">
        {t(`services.descriptions.${service.id}`, { defaultValue: service.description })}
      </p>
      {connection?.status === 'connected' && (
        <p className="text-sm text-muted-foreground">
          {t('services.connectedOn', {
            date: new Intl.DateTimeFormat(i18n.language, { dateStyle: 'long' }).format(new Date(connection.connectedAt)),
          })}
        </p>
      )}
      {connection?.status === 'broken' && <p className="text-sm text-destructive">{t(brokenKey(connection.reason))}</p>}
      <div className="mt-auto flex gap-2">
        {status !== 'connected' && (
          <Button
            className="flex-1"
            disabled={starting}
            aria-label={t(status === 'broken' ? 'services.reconnectName' : 'services.connectName', { name })}
            onClick={connect}
          >
            {t(status === 'broken' ? 'services.reconnect' : 'services.connect')}
          </Button>
        )}
        {connection !== undefined && (
          <DisconnectDialog name={name} disconnect={disconnect} focusAfter={() => heading.current?.focus()} />
        )}
      </div>
    </li>
  )
}
