import { useGetAbout } from '../api/generated/about/about'

/**
 * The names the server gives its services and nodes (`GET /about.json`), so
 * no screen hard-codes them. A type or a service the server does not list is
 * shown as it is.
 */
export function useCatalog() {
  const about = useGetAbout<unknown>()
  const services = about.data?.services ?? []

  const nodeName = (type: string) => {
    for (const service of services) {
      const node = service.nodes.find((n) => n.type === type)
      if (node !== undefined) {
        return `${service.name} · ${node.name}`
      }
    }
    return type
  }
  const serviceName = (id: string) => services.find((s) => s.id === id)?.name ?? id

  return { about, nodeName, serviceName }
}
