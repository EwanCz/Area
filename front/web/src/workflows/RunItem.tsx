import { Fragment, useId, useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import type { Run, WorkflowDefinition } from '../api/generated/areaApi.schemas'
import { english } from '../i18n/english'
import { formatDateTime, formatSeconds } from '../lib/format'
import { CheckIcon, ChevronIcon, CrossIcon } from '../components/icons'
import { cn } from '../lib/utils'
import { RunStatusBadge } from './RunStatusBadge'
import { stepErrorKey } from '../services/codes'
import { rowsOf, type Row } from './steps'

type Early = 'stoppedBefore' | 'stopped'

interface Props {
  run: Run
  /** The definition of the workflow, which says which nodes the run did not reach. */
  definition: WorkflowDefinition
  nodeName: (type: string) => string
}

/** One run: its status and date, and once opened, what each node of the workflow did. */
export function RunItem({ run, definition, nodeName }: Props) {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  const body = useId()
  const failed = run.steps.find((s) => s.status === 'failed')
  // A failed run with no failed step ended between two nodes. The contract says
  // one refused before any node holds the trigger's step only; any other was
  // stopped on its way, as by a cancelled run.
  const early: Early | undefined =
    run.status !== 'failed' || failed !== undefined ? undefined : run.steps.length <= 1 ? 'stoppedBefore' : 'stopped'

  const summary = [
    run.status === 'queued' && t('runs.summary.queued'),
    failed !== undefined && <Trans i18nKey="runs.summary.failedAt" values={{ node: nodeName(failed.type) }} components={english} />,
    early !== undefined && t(`runs.summary.${early}`),
    run.startedAt !== undefined && run.finishedAt !== undefined && formatSeconds(run.startedAt, run.finishedAt, i18n.language),
  ].filter((part) => part !== false && part !== undefined)

  return (
    <li className="rounded-lg border">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={body}
        onClick={() => setOpen(!open)}
        className={cn(
          'flex min-h-12 w-full flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2 text-left text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50',
          open && 'border-b',
        )}
      >
        <ChevronIcon className={cn('transition-transform', open && 'rotate-90')} />
        <RunStatusBadge status={run.status} />
        <span>{formatDateTime(run.createdAt, i18n.language)}</span>
        {summary.length > 0 && (
          <span className="ml-auto text-muted-foreground">
            {summary.map((part, i) => (
              <Fragment key={i}>
                {i > 0 && ' · '}
                {part}
              </Fragment>
            ))}
          </span>
        )}
      </button>
      <div id={body} hidden={!open} className="px-4 py-4 text-sm">
        {open && <RunSteps run={run} definition={definition} nodeName={nodeName} early={early} />}
      </div>
    </li>
  )
}

/** What each node of the workflow did in a run that ended; a run still waiting or running has no outcome yet. */
function RunSteps({ run, early, definition, nodeName }: Props & { early: Early | undefined }) {
  const { t } = useTranslation()
  if (run.status === 'queued' || run.status === 'running') {
    return <p className="text-muted-foreground">{t('runs.pending')}</p>
  }
  return (
    <>
      {early !== undefined && run.error !== undefined && (
        <p className="mb-4 font-medium text-destructive">
          <Trans i18nKey={`runs.${early}`} values={{ error: run.error }} components={english} />
        </p>
      )}
      <ol className="ml-2.5">
        {rowsOf(definition, run.steps).map((row) => (
          <StepRow key={row.id} row={row} name={nodeName(row.type)} />
        ))}
      </ol>
    </>
  )
}

/** One node of the workflow in the run: its name, and what became of it, in words. */
function StepRow({ row, name }: { row: Row; name: string }) {
  const { t } = useTranslation()
  const { outcome } = row
  const failed = outcome.kind === 'failed'
  const ran = outcome.kind !== 'notTaken' && outcome.kind !== 'notRun'
  // A failure whose code this client translates says why in its own language.
  const coded = outcome.kind === 'failed' ? stepErrorKey(outcome.errorCode) : undefined
  return (
    <li className={cn('relative border-l-2 pb-3.5 pl-5 last:pb-0', ran ? 'border-border' : 'border-dashed border-border')}>
      <span
        className={cn(
          'absolute top-0 -left-[11px] flex size-5 items-center justify-center rounded-full',
          failed
            ? 'border-2 border-destructive bg-background text-destructive'
            : ran
              ? 'bg-primary text-primary-foreground'
              : 'border-2 border-dashed border-input bg-background',
        )}
      >
        {failed ? <CrossIcon /> : ran && <CheckIcon />}
      </span>
      <div className={cn(!ran && 'text-muted-foreground')}>
        <span lang="en" className="font-semibold">
          {name}
        </span> <code className="text-xs text-muted-foreground">{row.id}</code>
        {row.branch !== undefined && <span className="text-muted-foreground"> · {t(`runs.branch.${row.branch}`)}</span>}
      </div>
      {outcome.kind === 'failed' ? (
        <>
          {coded === undefined ? (
            <p className="font-medium text-destructive">
              {outcome.error === undefined ? (
                t('runs.step.failed')
              ) : (
                <Trans i18nKey="runs.step.failedWith" values={{ error: outcome.error }} components={english} />
              )}
            </p>
          ) : (
            <>
              <p className="font-medium text-destructive">{t('runs.step.failedBecause', { reason: t(coded) })}</p>
              {outcome.error !== undefined && (
                <p className="text-xs text-muted-foreground">
                  <Trans i18nKey="runs.step.detail" values={{ error: outcome.error }} components={english} />
                </p>
              )}
            </>
          )}
          {outcome.params !== undefined && (
            <details className="mt-1.5 text-xs">
              <summary className="cursor-pointer text-muted-foreground">{t('runs.params')}</summary>
              <pre className="mt-1.5 overflow-x-auto rounded-md bg-muted px-2.5 py-2">{JSON.stringify(outcome.params, null, 2)}</pre>
            </details>
          )}
        </>
      ) : (
        <p className="text-muted-foreground">
          {outcome.kind === 'chose'
            ? t('runs.step.chose', { branch: t(`runs.branch.${outcome.branch}`) })
            : t(`runs.step.${outcome.kind}`)}
        </p>
      )}
    </li>
  )
}
