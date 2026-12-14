import { useMemo } from 'react'
import { useGetAbout } from '../api/generated/about/about'
import type { AboutNodeKind, AboutService } from '../api/generated/areaApi.schemas'

const catalogOf = (services: AboutService[]) => {
  const nodeOf = (type: string) => {
    for (const service of services) {
      const node = service.nodes.find((n) => n.type === type)
      if (node !== undefined) {
        return { service, node }
      }
    }
    return undefined
  }
  const nodeName = (type: string) => {
    const found = nodeOf(type)
    return found === undefined ? type : `${found.service.name} · ${found.node.name}`
  }
  const serviceName = (id: string) => services.find((s) => s.id === id)?.name ?? id
  /** The nodes of one kind, grouped by the service that offers them; a service with none is left out. */
  const nodesOf = (kind: AboutNodeKind) =>
    services.map((service) => ({ service, nodes: service.nodes.filter((n) => n.kind === kind) })).filter((s) => s.nodes.length > 0)
  return { services, nodeOf, nodeName, serviceName, nodesOf }
}

/** The lookups of one answer of `GET /about.json`; the same object until the answer changes. */
export type Catalog = ReturnType<typeof catalogOf>

/**
 * The names the server gives its services and nodes (`GET /about.json`), so
 * no screen hard-codes them. A type or a service the server does not list is
 * shown as it is.
 */
export function useCatalog() {
  const about = useGetAbout<unknown>()
  const catalog = useMemo(() => catalogOf(about.data?.services ?? []), [about.data])
  return { about, catalog, ...catalog }
}
