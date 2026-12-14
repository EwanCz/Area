import { useSearchParams } from 'react-router'

/** How many items a page of a list shows. */
export const pageSize = 20

// Up to nine digits: the offset stays an integer the server reads, and an
// address with anything else in `page` shows the first page.
const pagePattern = /^[1-9]\d{0,8}$/

/** The page `?page=` asks for, from 1 to 999 999 999, and the query that reads it. */
export function usePage() {
  const [params] = useSearchParams()
  const raw = params.get('page') ?? ''
  const page = pagePattern.test(raw) ? Number(raw) : 1
  return { page, query: { limit: pageSize, offset: (page - 1) * pageSize } }
}
