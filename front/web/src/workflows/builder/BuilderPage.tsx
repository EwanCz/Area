import { Background, Controls, ReactFlow, useReactFlow, type AriaLabelConfig } from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { useEffect, useId, useMemo, useReducer, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'
import { ProblemCode, type ProblemField } from '../../api/generated/areaApi.schemas'
import { useListConnections } from '../../api/generated/connections/connections'
import { useSWRConfig } from 'swr'
import { createWorkflow, getGetWorkflowKey, replaceWorkflow, useGetWorkflow } from '../../api/generated/workflows/workflows'
import { hasProblemCode } from '../../api/problem'
import { Alert } from '../../components/Alert'
import { ErrorMessage } from '../../components/ErrorMessage'
import { FormField } from '../../components/FormField'
import { LoadState } from '../../components/LoadState'
import { Button } from '../../components/ui/button'
import { together } from '../../lib/together'
import { cn } from '../../lib/utils'
import { ProviderFailure } from '../../services/ProviderFailure'
import { providerReturn } from '../../services/providerReturn'
import { useCatalog } from '../catalog'
import { BuilderContext, type Builder } from './context'
import { walk } from '../walk'
import { emptyDraft, fromDefinition, reduce, toInput, type Action, type Draft } from './draft'
import { layout } from './layout'
import { AppendNode, InsertNode, PickNode, StepNode } from './nodes'
import { Refusal } from './Refusal'
import { draftFor, forgetDraft } from './savedDraft'
import { StepPanel } from './StepPanel'

const idsOf = (draft: Draft) => new Set(walk(draft).map((l) => l.step.id))

/** Drops what the server refused in what the user just changed in `draft`: it no longer holds. */
const settled = (refused: ProblemField[], action: Action, draft: Draft): ProblemField[] => {
  switch (action.type) {
    case 'rename':
      return refused.filter((f) => f.step !== undefined || f.field !== 'name')
    case 'setParam':
      return refused.filter((f) => f.step !== action.id || f.field !== action.name)
    case 'remove': {
      // A condition goes with its branches: every step that leaves the draft.
      const left = idsOf(reduce(draft, action))
      const gone = [...idsOf(draft)].filter((id) => !left.has(id))
      return refused.filter((f) => f.step === undefined || !gone.includes(f.step))
    }
    default:
      return refused
  }
}

const nodeTypes = { step: StepNode, insert: InsertNode, append: AppendNode, pick: PickNode }

// Never larger than life: a draft of one step would otherwise fill the canvas.
const fitOptions = { maxZoom: 1 }

/** Fits the view again when a step comes or goes, so a new step is never off screen. */
function FitOnGrowth({ count }: { count: number }) {
  const { fitView } = useReactFlow()
  useEffect(() => {
    void fitView({ ...fitOptions, duration: 200 })
  }, [count, fitView])
  return null
}

/**
 * The builder: `/workflows/new` makes a workflow, `/workflows/:id/edit`
 * changes one. It starts from the draft kept before connecting a service,
 * else from the workflow, else from nothing.
 */
export function BuilderPage() {
  const { t } = useTranslation()
  const { id } = useParams()
  const { pathname } = useLocation()
  const { about } = useCatalog()
  const workflow = useGetWorkflow(id ?? '', { swr: { enabled: id !== undefined } })
  const [kept] = useState(() => draftFor(pathname))
  useEffect(() => forgetDraft(), [])

  let initial: Draft | undefined = kept
  if (initial === undefined) {
    if (id === undefined) {
      initial = emptyDraft
    } else if (workflow.data !== undefined) {
      initial = fromDefinition(workflow.data.name, workflow.data.definition)
    }
  }

  // The catalogue first: a new workflow asks for no workflow, whose data never comes.
  const loaded = together(about, workflow)
  if (initial === undefined || about.data === undefined) {
    return (
      <main>
        <h1 className="text-2xl font-semibold tracking-tight">{t('pages.builder.title')}</h1>
        <div className="mt-6">
          <LoadState error={loaded.error} retry={loaded.retry} />
        </div>
      </main>
    )
  }
  return <BuilderScreen id={id} initial={initial} />
}

/**
 * The canvas draws the steps; the panel sets the one chosen. The server checks
 * the workflow when it is saved, and what it refuses is shown on the step and
 * the parameter it names.
 */
function BuilderScreen({ id, initial }: { id: string | undefined; initial: Draft }) {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const { about, catalog } = useCatalog()
  const connections = useListConnections<unknown>().data?.items
  const { mutate } = useSWRConfig()
  const [draft, dispatchDraft] = useReducer(reduce, initial)

  const [selected, setSelected] = useState<string>()
  const heading = useRef<HTMLHeadingElement>(null)
  const canvas = useRef<HTMLElement>(null)

  const [refused, setRefused] = useState<ProblemField[]>([])
  const [failure, setFailure] = useState<unknown>()
  const [saving, setSaving] = useState(false)
  const needsId = useId()

  const builder = useMemo<Builder>(() => {
    const dispatch = (action: Action) => {
      setRefused((current) => settled(current, action, draft))
      dispatchDraft(action)
    }
    return {
      draft,
      dispatch,
      catalog,
      connections,
      selected,
      select: setSelected,
      focusPanel: () => heading.current?.focus(),
      remove: (step) => {
        dispatch({ type: 'remove', id: step })
        canvas.current?.focus()
      },
      refusedIn: (step) => refused.filter((f) => f.step === step),
    }
  }, [draft, catalog, connections, selected, refused])

  // Not on the name: typing it moves nothing on the canvas.
  const { trigger, reactions, condition } = draft
  const thenLabel = t('builder.then')
  const elseLabel = t('builder.else')
  const { nodes, edges } = useMemo(
    () => layout({ trigger, reactions, condition }, { then: thenLabel, else: elseLabel }),
    [trigger, reactions, condition, thenLabel, elseLabel],
  )
  const ariaLabelConfig = useMemo<Partial<AriaLabelConfig>>(
    () => ({
      'node.a11yDescription.default': t('builder.flow.nodeDescription'),
      'node.a11yDescription.keyboardDisabled': t('builder.flow.nodeDescription'),
      'node.a11yDescription.ariaLiveMessage': ({ x, y }) => t('builder.flow.moved', { x, y }),
      'edge.a11yDescription.default': t('builder.flow.edgeDescription'),
      'controls.ariaLabel': t('builder.flow.controls'),
      'controls.zoomIn.ariaLabel': t('builder.flow.zoomIn'),
      'controls.zoomOut.ariaLabel': t('builder.flow.zoomOut'),
      'controls.fitView.ariaLabel': t('builder.flow.fitView'),
      'controls.interactive.ariaLabel': t('builder.flow.interactive'),
      'minimap.ariaLabel': t('builder.flow.minimap'),
      'handle.ariaLabel': t('builder.flow.handle'),
    }),
    [t],
  )

  const input = toInput(draft)
  const save = async () => {
    if (input === undefined || saving) {
      return
    }
    setSaving(true)
    setFailure(undefined)
    setRefused([])
    try {
      const saved = id === undefined ? await createWorkflow(input) : await replaceWorkflow(id, input)
      // The workflow's page opens on what was saved, not on what it read before.
      await mutate(getGetWorkflowKey(saved.id), saved, { revalidate: false })
      await navigate(`/workflows/${saved.id}`)
    } catch (error) {
      const errors = hasProblemCode(error, ProblemCode.CodeWorkflowInvalid) ? error.problem.errors : undefined
      if (errors !== undefined && errors.length > 0) {
        setRefused(errors)
      } else {
        setFailure(error)
      }
      setSaving(false)
    }
  }

  const steps = idsOf(draft)
  const nameRefused = refused.filter((f) => f.step === undefined && f.field === 'name')
  // What names no step of the draft, nor the name, is about the whole workflow.
  const general = refused.filter((f) => !(f.step !== undefined && steps.has(f.step)) && !nameRefused.includes(f))
  const marked = refused.length - general.length
  const back = providerReturn(params, about.data?.services, connections)
  // What is marked on a step or a field is not announced there: it is here.
  let news = ''
  if (marked > 0) {
    news = t('builder.errors.summary', { count: marked })
  } else if (back.connected !== undefined) {
    news = t('services.connected', { name: back.connected })
  }

  return (
    <BuilderContext value={builder}>
      {/* Side by side from md up; on a narrow screen the panel goes under the canvas and the page scrolls. */}
      <main className="-m-6 flex flex-col md:h-[calc(100svh-3.5rem)]">
        <h1 className="sr-only">{t('pages.builder.title')}</h1>
        <div className="flex flex-wrap items-start gap-x-6 gap-y-3 border-b px-6 py-3">
          <Link to={id === undefined ? '/workflows' : `/workflows/${id}`} className="mt-7 text-sm underline-offset-4 hover:underline">
            ← {t('builder.back')}
          </Link>
          <div className="w-full sm:w-80">
            <FormField
              label={t('builder.name')}
              value={draft.name}
              maxLength={100}
              onChange={(event) => builder.dispatch({ type: 'rename', name: event.target.value })}
              error={nameRefused.length > 0 ? <Refusal fields={nameRefused} prefixKey="builder.errors.name" /> : undefined}
            />
          </div>
          <div className="ml-auto flex items-center gap-3 self-center">
            {input === undefined && (
              <span id={needsId} className="text-sm text-muted-foreground">
                {t('builder.needsTrigger')}
              </span>
            )}
            {/* aria-disabled, not disabled: the button keeps the focus and says why with its description. */}
            <Button
              aria-disabled={input === undefined || saving}
              aria-describedby={input === undefined ? needsId : undefined}
              onClick={() => void save()}
            >
              {saving ? t('builder.saving') : t('builder.save')}
            </Button>
          </div>
        </div>
        <div className="space-y-2 px-6 [&>*]:mt-3">
          {/* Always there, so that a screen reader announces what appears in it. */}
          <output className={cn('block text-sm empty:sr-only', marked > 0 && 'text-destructive')}>{news}</output>
          <ProviderFailure failed={back.failed} />
          <ErrorMessage error={failure} />
          {general.length > 0 && (
            <Alert>
              <p className="font-medium">{t('builder.errors.workflow')}</p>
              <ul lang="en" className="mt-1 list-disc pl-5">
                {general.map((f, i) => (
                  <li key={i}>{f.detail}</li>
                ))}
              </ul>
            </Alert>
          )}
        </div>
        <div className="flex flex-col md:min-h-0 md:flex-1 md:flex-row">
          <section
            ref={canvas}
            tabIndex={-1}
            aria-label={t('builder.canvas')}
            className="h-[28rem] min-w-0 border-b outline-none md:h-auto md:flex-1 md:border-r md:border-b-0"
          >
            <ReactFlow
              nodes={nodes}
              edges={edges}
              nodeTypes={nodeTypes}
              fitView
              fitViewOptions={fitOptions}
              nodesDraggable={false}
              nodesConnectable={false}
              nodesFocusable={false}
              edgesFocusable={false}
              elementsSelectable={false}
              ariaLabelConfig={ariaLabelConfig}
            >
              <Background />
              <FitOnGrowth count={nodes.length} />
              <Controls showInteractive={false} />
            </ReactFlow>
          </section>
          <aside aria-label={t('builder.panel')} className="md:w-96 md:shrink-0 md:overflow-y-auto">
            <StepPanel headingRef={heading} />
          </aside>
        </div>
      </main>
    </BuilderContext>
  )
}

/** The builder of an existing workflow, started again when the workflow changes. */
export function EditBuilderPage() {
  const { id } = useParams()
  return <BuilderPage key={id} />
}
