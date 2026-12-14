import { Handle, Position, type NodeProps } from '@xyflow/react'
import { flushSync } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { PlusIcon, TrashIcon } from '../../components/icons'
import { Badge } from '../../components/ui/badge'
import { cn } from '../../lib/utils'
import { AddMenu, TriggerMenu } from './AddMenu'
import { useBuilder } from './context'
import type { Place } from '../walk'
import type { BuilderNode, StepNodeData } from './layout'

type Props<T extends BuilderNode['type']> = NodeProps<Extract<BuilderNode, { type: T }>>

// The edges need ends to draw from; nobody draws an edge by hand, so they are
// neither shown nor connectable.
const Ends = () => (
  <>
    <Handle type="target" position={Position.Top} isConnectable={false} className="!opacity-0" />
    <Handle type="source" position={Position.Bottom} isConnectable={false} className="!opacity-0" />
  </>
)

const kindOf = (spot: StepNodeData['spot']) =>
  spot.place === 'trigger' ? 'action' : spot.place === 'condition' ? 'condition' : 'reaction'

/**
 * The branch a list belongs to, as a translation context: the canvas shows it
 * with lines, which a screen reader does not see, so the words say it too.
 */
const branchOf = (place: Place) => (place === 'chain' ? undefined : place)

/** A step: its service and kind, its name, which opens its settings, and a button that removes it. */
export function StepNode({ data: { step, spot } }: Props<'step'>) {
  const { t } = useTranslation()
  const { catalog, selected, select, focusPanel, remove, refusedIn } = useBuilder()
  const found = catalog.nodeOf(step.type)
  const name = found?.node.name ?? step.type
  const service = found?.service.name ?? catalog.serviceName(step.type.split('.')[0] ?? '')
  const refused = refusedIn(step.id).length
  const isSelected = selected === step.id

  return (
    <div
      className={cn(
        // React Flow skips nopan on non-draggable nodes; without it, pressing a button pans the canvas.
        'nodrag nopan flex h-full flex-col justify-between rounded-lg border bg-card px-3 py-2 text-card-foreground shadow-xs',
        isSelected && 'border-2 border-primary ring-3 ring-ring/15',
        refused > 0 && 'border-2 border-destructive',
      )}
    >
      <Ends />
      <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <span className="truncate">
          {service} · {t(`builder.kind.${kindOf(spot)}`, { context: 'index' in spot ? branchOf(spot.place) : undefined })}
        </span>
        <span className="flex items-center gap-1">
          {refused > 0 && <Badge variant="destructive">{t('builder.errors.count', { count: refused })}</Badge>}
          <button
            type="button"
            aria-label={t('builder.remove', { name })}
            className="flex size-6 items-center justify-center rounded-md hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
            onClick={() => remove(step.id)}
          >
            <TrashIcon className="size-3.5" />
          </button>
        </span>
      </div>
      <button
        type="button"
        aria-current={isSelected ? 'true' : undefined}
        lang="en"
        className="truncate rounded-sm text-left text-sm font-semibold focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
        onClick={() => {
          // Rendered at once, so the panel shows this step before it takes the focus.
          flushSync(() => select(step.id))
          focusPanel()
        }}
      >
        {name}
      </button>
    </div>
  )
}

/** The "+" between two steps. */
export function InsertNode({ data: { place, index } }: Props<'insert'>) {
  const { t } = useTranslation()
  return (
    <AddMenu place={place} index={index}>
      <button
        type="button"
        aria-label={t('builder.insertHere', { context: branchOf(place) })}
        className="nodrag nopan flex size-7 items-center justify-center rounded-full border border-input bg-background hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
      >
        <PlusIcon className="size-4" />
      </button>
    </AddMenu>
  )
}

const dashed =
  'nodrag nopan flex h-full w-full items-center justify-center gap-2 rounded-lg border-[1.5px] border-dashed border-input bg-background text-sm font-medium hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none'

/** The button after the last step of a list. */
export function AppendNode({ data: { place, index } }: Props<'append'>) {
  const { t } = useTranslation()
  const { draft } = useBuilder()
  // At the end of the chain of a draft without condition, the step may be one.
  const label =
    place === 'chain' && draft.condition === undefined ? t('builder.addStep') : t('builder.addReaction', { context: branchOf(place) })
  return (
    <>
      <Ends />
      <AddMenu place={place} index={index}>
        <button type="button" className={dashed}>
          <PlusIcon /> {label}
        </button>
      </AddMenu>
    </>
  )
}

/** Where the trigger goes while the draft has none. */
export function PickNode() {
  const { t } = useTranslation()
  return (
    <>
      <Ends />
      <TriggerMenu>
        <button type="button" className={dashed}>
          <PlusIcon /> {t('builder.chooseTrigger')}
        </button>
      </TriggerMenu>
    </>
  )
}
