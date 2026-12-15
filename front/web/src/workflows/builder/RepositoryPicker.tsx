import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { useSWRConfig } from 'swr'
import useSWRInfinite from 'swr/infinite'
import type { GithubRepositoryPage, ListGithubRepositoriesParams } from '../../api/generated/areaApi.schemas'
import { getListConnectionsKey, getListGithubRepositoriesKey, listGithubRepositories } from '../../api/generated/connections/connections'
import { ApiError } from '../../api/problem'
import { Button } from '../../components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu'
import { useFocusAfterChoice } from './focus'

/** The service whose repositories the server lists, and the parameter that takes one. */
export const repositoryService = 'github'
export const repositoryParam = 'repository'

/** How many repositories a request asks for: the most the server answers. */
export const repositoriesPerPage = 100

type Key = readonly [string, ListGithubRepositoriesParams]

/** The pages of repositories asked for so far; the next one is asked from where the last ended. */
const pageKey = (index: number, previous: GithubRepositoryPage | null): Key | null =>
  previous !== null && previous.items.length === 0
    ? null
    : (getListGithubRepositoriesKey({ limit: repositoriesPerPage, offset: index * repositoriesPerPage }) as unknown as Key)

/**
 * What the open menu holds: the repositories of the user at GitHub, a page at
 * a time, or why there are none. It is mounted when the menu opens, so the
 * server is asked only then.
 */
function Repositories({ pick, focus }: { pick: (fullName: string) => () => void; focus: ReturnType<typeof useFocusAfterChoice> }) {
  const { t } = useTranslation()
  const { mutate } = useSWRConfig()
  const { data, error, size, setSize, isValidating, mutate: retry } = useSWRInfinite<GithubRepositoryPage>(
    pageKey,
    (key: Key) => listGithubRepositories(key[1]),
    { shouldRetryOnError: false, revalidateFirstPage: false, revalidateOnFocus: false },
  )

  // The connection no longer works: the panel says so, with the way to connect it again.
  const conflict = error instanceof ApiError && error.status === 409
  useEffect(() => {
    if (conflict) {
      void mutate(getListConnectionsKey())
    }
  }, [conflict, mutate])

  const items = data?.flatMap((page) => page.items) ?? []
  const total = data?.at(-1)?.total ?? 0
  // Said as text, not as an item: the focus is on the menu while the list loads, and an item that goes would take it away.
  const say = (text: string) => (
    <DropdownMenuLabel asChild className="whitespace-normal font-normal">
      <output>{text}</output>
    </DropdownMenuLabel>
  )

  return (
    <>
      {data !== undefined && total > 0 && (
        <DropdownMenuLabel>{t('builder.repositories.count', { shown: items.length, total })}</DropdownMenuLabel>
      )}
      {items.map((repository) => (
        <DropdownMenuItem
          key={repository.repositoryId}
          onSelect={() => focus.then(pick(repository.fullName))}
        >
          {repository.fullName}
        </DropdownMenuItem>
      ))}
      {data === undefined && error === undefined && say(t('builder.repositories.loading'))}
      {data !== undefined && total === 0 && error === undefined && say(t('builder.repositories.none'))}
      {error !== undefined && (
        <>
          {say(t(conflict ? 'builder.repositories.notConnected' : 'builder.repositories.failed'))}
          {!conflict && (
            <DropdownMenuItem onSelect={(event) => { event.preventDefault(); void (data === undefined ? retry() : setSize(size)) }}>
              {t('builder.repositories.retry')}
            </DropdownMenuItem>
          )}
        </>
      )}
      {error === undefined && items.length > 0 && items.length < total && (
        <DropdownMenuItem
          aria-disabled={isValidating}
          // The menu stays open, and the focus on this item, which stays where the list ends.
          onSelect={(event) => {
            event.preventDefault()
            if (!isValidating) {
              void setSize(size + 1)
            }
          }}
        >
          {t(isValidating ? 'builder.repositories.loadingMore' : 'builder.repositories.more')}
        </DropdownMenuItem>
      )}
    </>
  )
}

/**
 * Next to the field of a repository: a menu of the repositories the user can
 * reach, which fills the field. The field stays a text field the user can type
 * in, whether the list loads, fails or is empty.
 */
export function RepositoryPicker({ pick }: { pick: (fullName: string) => () => void }) {
  const { t } = useTranslation()
  const focus = useFocusAfterChoice()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button type="button" variant="outline" size="xs">
          {t('builder.repositories.pick')} <span aria-hidden="true">▾</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" onCloseAutoFocus={focus.onCloseAutoFocus} className="max-w-[min(32rem,90vw)]">
        <Repositories pick={pick} focus={focus} />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
