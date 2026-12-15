import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useSearchParams } from 'react-router'
import { useGetAbout } from '../api/generated/about/about'
import { deleteConnection, useListConnections } from '../api/generated/connections/connections'
import { ErrorMessage } from '../components/ErrorMessage'
import { LoadState } from '../components/LoadState'
import { together } from '../lib/together'
import { forgetDraft, returnPathFor } from '../workflows/builder/savedDraft'
import { connectionOf, useConnect } from './connect'
import { ProviderFailure } from './ProviderFailure'
import { providerReturn } from './providerReturn'
import { ServiceCard } from './ServiceCard'

/** The services the server offers, which the user connects and disconnects. */
export function ServicesPage() {
  const { t } = useTranslation()
  const about = useGetAbout<unknown>()
  const connections = useListConnections<unknown>()
  const [params, setParams] = useSearchParams()
  const { starting, failure, connect: start, forgetFailure } = useConnect()
  const [disconnected, setDisconnected] = useState<string>()

  // What the last action said no longer holds once the user acts again.
  const forget = () => {
    forgetFailure()
    setDisconnected(undefined)
    setParams({}, { replace: true })
  }

  // A connection started here comes back here, whatever draft the builder
  // kept for an attempt the user left.
  const connect = async (service: string) => {
    forget()
    forgetDraft()
    await start(service)
  }

  const disconnect = async (service: string, name: string) => {
    await deleteConnection(service)
    forget()
    setDisconnected(name)
    await connections.mutate((list) => list && { items: list.items.filter((c) => c.service !== service) }, {
      revalidate: false,
    })
  }

  // Back from a connection the builder started: the user returns to it, with
  // what the provider answered.
  const builder = returnPathFor(params.get('service'))
  if (builder !== undefined) {
    return <Navigate to={`${builder}?${params.toString()}`} replace />
  }

  // A service that needs no account has nothing to connect.
  const services = about.data?.services.filter((s) => s.auth === 'oauth2')
  const back = providerReturn(params, services, connections.data?.items)
  let news = ''
  if (disconnected !== undefined) {
    news = t('services.disconnected', { name: disconnected })
  } else if (back.connected !== undefined) {
    news = t('services.connected', { name: back.connected })
  }

  const loaded = together(about, connections)

  return (
    <main>
      <h1 className="text-2xl font-semibold tracking-tight">{t('pages.services.title')}</h1>
      <p className="mt-1 text-sm text-muted-foreground">{t('services.subtitle')}</p>
      <div className="mt-6 space-y-4">
        {/* Always there, so that a screen reader announces what appears in it. */}
        <output className="block text-sm empty:sr-only">{news}</output>
        <ErrorMessage error={failure} />
        <ProviderFailure failed={back.failed} />
        {services !== undefined && loaded.data !== undefined ? (
          services.length === 0 ? (
            <p className="text-sm">{t('services.empty')}</p>
          ) : (
            <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,20rem),1fr))] gap-4">
              {services.map((service) => (
                <ServiceCard
                  key={service.id}
                  service={service}
                  connection={connectionOf(connections.data?.items, service.id)}
                  starting={starting}
                  connect={() => void connect(service.id)}
                  disconnect={() => disconnect(service.id, service.name)}
                />
              ))}
            </ul>
          )
        ) : (
          <LoadState error={loaded.error} retry={loaded.retry} />
        )}
      </div>
    </main>
  )
}
