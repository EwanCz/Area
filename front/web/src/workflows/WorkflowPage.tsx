import { useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { useListWorkflowRuns } from '../api/generated/runs/runs'
import { useGetWorkflow } from '../api/generated/workflows/workflows'
import { ApiError } from '../api/problem'
import { english } from '../i18n/english'
import { LoadState } from '../components/LoadState'
import { Pager } from '../components/Pager'
import { usePage } from '../components/usePage'
import { Button } from '../components/ui/button'
import { together } from '../lib/together'
import { Blockers } from './Blockers'
import { useCatalog } from './catalog'
import { EnabledSwitch, SwitchFailureMessage, type SwitchFailure } from './EnabledSwitch'
import { polling } from './refresh'
import { RunItem } from './RunItem'

// The server answers 404 for a workflow that is not the user's, and 400 for an id that is no UUID.
const isMissing = (error: unknown) => error instanceof ApiError && (error.status === 404 || error.status === 400)

/** One workflow: its state, a link to edit it, and its runs, newest first, with what each node did. */
export function WorkflowPage() {
  const { t } = useTranslation()
  const { id = '' } = useParams()
  const { query } = usePage()
  const workflow = useGetWorkflow<unknown>(id)
  const runs = useListWorkflowRuns<unknown>(id, query, { swr: polling })
  const { about, nodeName, serviceName } = useCatalog()
  const [failure, setFailure] = useState<SwitchFailure>()

  const back = (
    <Link to="/workflows" className="text-sm underline underline-offset-4">
      ← {t('pages.workflows.title')}
    </Link>
  )

  if (isMissing(workflow.error)) {
    return (
      <main>
        {back}
        <h1 className="mt-3 text-2xl font-semibold tracking-tight">{t('workflows.notFound')}</h1>
        <p className="mt-2 text-sm">{t('errors.codes.workflow.not_found')}</p>
      </main>
    )
  }

  const loaded = together(workflow, about)
  const shown = loaded.data?.[0]
  if (shown === undefined) {
    return (
      <main className="space-y-4">
        {back}
        <LoadState error={loaded.error} retry={loaded.retry} />
      </main>
    )
  }

  return (
    <main className="max-w-4xl">
      {back}
      <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">{shown.name}</h1>
          <p className="mt-1 text-sm text-muted-foreground">
            <Trans i18nKey="workflows.when" values={{ trigger: nodeName(shown.definition.trigger.type) }} components={english} />
          </p>
          <Blockers blocks={shown.blockedBy} serviceName={serviceName} />
        </div>
        <div className="flex items-center gap-4">
          <span className="flex items-center gap-3 text-sm font-medium">
            <span aria-hidden="true">{t('workflows.columns.enabled')}</span>
            <EnabledSwitch
              workflow={shown}
              applied={(updated) => workflow.mutate(updated, { revalidate: false })}
              failed={setFailure}
            />
          </span>
          <Button asChild variant="outline">
            <Link to={`/workflows/${shown.id}/edit`}>{t('workflows.edit')}</Link>
          </Button>
        </div>
      </div>
      <div className="mt-4">
        <SwitchFailureMessage failure={failure} />
      </div>

      <section aria-labelledby="runs" className="mt-8 space-y-4">
        <div>
          <h2 id="runs" className="text-lg font-semibold">
            {t('runs.title')}
          </h2>
          <p className="mt-1 text-sm text-muted-foreground">{t('runs.subtitle')}</p>
        </div>
        {runs.data === undefined ? (
          <LoadState error={runs.error} retry={() => void runs.mutate()} />
        ) : runs.data.total === 0 ? (
          <p className="text-sm">{t('runs.empty')}</p>
        ) : (
          <>
            <ol className="flex flex-col gap-2">
              {runs.data.items.map((run) => (
                <RunItem key={run.id} run={run} definition={shown.definition} nodeName={nodeName} />
              ))}
            </ol>
            <Pager total={runs.data.total} shown={runs.data.items.length} label={t('pager.runs')} />
          </>
        )}
      </section>
    </main>
  )
}
