import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { useGetAbout } from '../api/generated/about/about'
import { deleteConnection, startConnection, useListConnections } from '../api/generated/connections/connections'
import { ErrorMessage } from '../components/ErrorMessage'
import { Button } from '../components/ui/button'
import { connectErrorKey } from './codes'
import { leaveFor } from './leaveFor'
import { ServiceCard } from './ServiceCard'

/** The services the server offers, which the user connects and disconnects. */
export function ServicesPage() {
  const { t } = useTranslation()
  const about = useGetAbout<unknown>()
  const connections = useListConnections<unknown>()
  const [params, setParams] = useSearchParams()
  const [starting, setStarting] = useState(false)
  const [failure, setFailure] = useState<unknown>()
  const [disconnected, setDisconnected] = useState<string>()

  // Going back from the provider may show this page as it was left.
  useEffect(() => {
    const shown = () => setStarting(false)
    window.addEventListener('pageshow', shown)
    return () => window.removeEventListener('pageshow', shown)
  }, [])

  // What the last action said no longer holds once the user acts again.
  const forget = () => {
    setFailure(undefined)
    setDisconnected(undefined)
    setParams({}, { replace: true })
  }

  const connect = async (service: string) => {
    forget()
    setStarting(true)
    try {
      leaveFor((await startConnection({ service })).authorizationUrl)
    } catch (error) {
      setFailure(error)
      setStarting(false)
    }
  }

  const disconnect = async (service: string, name: string) => {
    await deleteConnection(service)
    forget()
    setDisconnected(name)
    await connections.mutate((list) => list && { items: list.items.filter((c) => c.service !== service) }, {
      revalidate: false,
    })
  }

  // A service that needs no account has nothing to connect.
  const services = about.data?.services.filter((s) => s.auth === 'oauth2')
  const connectionOf = (id: string) => connections.data?.items.find((c) => c.service === id)

  // The address is the provider's callback's, or anyone's: it names a service
  // only if the server lists it, and says "connected" only if it is.
  const returned = services?.find((s) => s.id === params.get('service'))
  const error = params.get('error')
  let news = ''
  if (disconnected !== undefined) {
    news = t('services.disconnected', { name: disconnected })
  } else if (returned !== undefined && error === null && connectionOf(returned.id)?.status === 'connected') {
    news = t('services.connected', { name: returned.name })
  }

  const loadError = about.data === undefined ? about.error : connections.data === undefined ? connections.error : undefined

  return (
    <main>
      <h1 className="text-2xl font-semibold tracking-tight">{t('pages.services.title')}</h1>
      <p className="mt-1 text-sm text-muted-foreground">{t('services.subtitle')}</p>
      <div className="mt-6 space-y-4">
        {/* Always there, so that a screen reader announces what appears in it. */}
        <output className="block text-sm empty:sr-only">{news}</output>
        <ErrorMessage error={failure} />
        {returned !== undefined && error !== null && (
          <p role="alert" className="rounded-md border border-destructive/50 bg-destructive/10 px-3 py-2 text-sm">
            {t('services.notConnected', { name: returned.name })} {t(connectErrorKey(error))}
          </p>
        )}
        {services !== undefined && connections.data !== undefined ? (
          services.length === 0 ? (
            <p className="text-sm">{t('services.empty')}</p>
          ) : (
            <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,20rem),1fr))] gap-4">
              {services.map((service) => (
                <ServiceCard
                  key={service.id}
                  service={service}
                  connection={connectionOf(service.id)}
                  starting={starting}
                  connect={() => void connect(service.id)}
                  disconnect={() => disconnect(service.id, service.name)}
                />
              ))}
            </ul>
          )
        ) : loadError !== undefined ? (
          <div className="max-w-sm space-y-4">
            <ErrorMessage error={loadError} />
            <Button
              onClick={() => {
                void about.mutate()
                void connections.mutate()
              }}
            >
              {t('session.retry')}
            </Button>
          </div>
        ) : (
          <output className="block text-sm">{t('session.loading')}</output>
        )}
      </div>
    </main>
  )
}
