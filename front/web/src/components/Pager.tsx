import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Button } from './ui/button'
import { usePage } from './usePage'

interface Props {
  /** How many items the whole list holds; never 0, which the screen says in its own words. */
  total: number
  /** How many items this page holds. */
  shown: number
  label: string
}

/** Where the page `?page=` asks for sits in the list, and the links to the pages around it. */
export function Pager({ total, shown, label }: Props) {
  const { t } = useTranslation()
  const { page, query } = usePage()
  if (shown === 0) {
    return (
      <p className="text-sm">
        {t('pager.emptyPage')}{' '}
        <Link to={{ search: '' }} className="underline underline-offset-4">
          {t('pager.first')}
        </Link>
      </p>
    )
  }
  const from = query.offset + 1
  const to = query.offset + shown
  // A page that does not exist is a disabled button, not a link.
  const step = (target: number, exists: boolean, text: string) => (
    <Button asChild={exists} variant="outline" size="sm" disabled={!exists}>
      {exists ? <Link to={{ search: `?page=${target}` }}>{text}</Link> : text}
    </Button>
  )
  return (
    <nav aria-label={label} className="flex flex-wrap items-center justify-between gap-2 text-sm">
      <span className="text-muted-foreground">{t('pager.range', { from, to, total })}</span>
      <div className="flex gap-2">
        {step(page - 1, page > 1, t('pager.previous'))}
        {step(page + 1, to < total, t('pager.next'))}
      </div>
    </nav>
  )
}
