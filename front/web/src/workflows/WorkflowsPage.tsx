import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Workflow } from '../api/generated/areaApi.schemas'
import { useListWorkflows } from '../api/generated/workflows/workflows'
import { LoadState } from '../components/LoadState'
import { Pager } from '../components/Pager'
import { Button } from '../components/ui/button'
import { usePage } from '../components/usePage'
import { formatDateTime } from '../lib/format'
import { together } from '../lib/together'
import { Blockers } from './Blockers'
import { useCatalog } from './catalog'
import { EnabledSwitch, SwitchFailureMessage, type SwitchFailure } from './EnabledSwitch'
import { polling } from './refresh'
import { RunStatusBadge } from './RunStatusBadge'

/** The workflows of the user, one page at a time: their trigger, whether they are on, and their last run. */
export function WorkflowsPage() {
  const { t, i18n } = useTranslation()
  const { query } = usePage()
  const workflows = useListWorkflows<unknown>(query, { swr: polling })
  const { about, nodeName, serviceName } = useCatalog()
  const [failure, setFailure] = useState<SwitchFailure>()

  const applied = (updated: Workflow) =>
    workflows.mutate(
      (list) => list && { ...list, items: list.items.map((w) => (w.id === updated.id ? updated : w)) },
      { revalidate: false },
    )

  const loaded = together(workflows, about)
  const list = loaded.data?.[0]

  return (
    <main>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('pages.workflows.title')}</h1>
          <p className="mt-1 text-sm text-muted-foreground">{t('workflows.subtitle')}</p>
        </div>
        <Button asChild>
          <Link to="/workflows/new">{t('workflows.new')}</Link>
        </Button>
      </div>
      <div className="mt-6 space-y-4">
        <SwitchFailureMessage failure={failure} />
        {list === undefined ? (
          <LoadState error={loaded.error} retry={loaded.retry} />
        ) : list.total === 0 ? (
          <p className="text-sm">{t('workflows.empty')}</p>
        ) : (
          <>
            {list.items.length > 0 && (
              <div className="overflow-x-auto rounded-lg border">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="border-b text-left text-muted-foreground">
                      <th scope="col" className="px-4 py-2.5 font-medium">
                        {t('workflows.columns.name')}
                      </th>
                      <th scope="col" className="px-4 py-2.5 font-medium">
                        {t('workflows.columns.trigger')}
                      </th>
                      <th scope="col" className="px-4 py-2.5 font-medium">
                        {t('workflows.columns.lastRun')}
                      </th>
                      <th scope="col" className="px-4 py-2.5 text-right font-medium">
                        {t('workflows.columns.enabled')}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {list.items.map((workflow) => (
                      <tr key={workflow.id} className="border-b last:border-b-0">
                        <td className="px-4 py-3.5 align-top">
                          <Link to={`/workflows/${workflow.id}`} className="font-semibold underline underline-offset-4">
                            {workflow.name}
                          </Link>
                          <Blockers blocks={workflow.blockedBy} serviceName={serviceName} />
                        </td>
                        <td className="px-4 py-3.5 align-top">
                          <span lang="en">{nodeName(workflow.definition.trigger.type)}</span>
                        </td>
                        <td className="px-4 py-3.5 align-top">
                          {workflow.lastRun === undefined ? (
                            <span className="text-muted-foreground">{t('workflows.noRun')}</span>
                          ) : (
                            <span className="flex flex-wrap items-center gap-2">
                              <RunStatusBadge status={workflow.lastRun.status} />
                              <span className="text-muted-foreground">
                                {formatDateTime(workflow.lastRun.createdAt, i18n.language)}
                              </span>
                            </span>
                          )}
                        </td>
                        <td className="px-4 py-3.5 text-right align-top">
                          <EnabledSwitch workflow={workflow} applied={applied} failed={setFailure} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            <Pager total={list.total} shown={list.items.length} label={t('pager.workflows')} />
          </>
        )}
      </div>
    </main>
  )
}
