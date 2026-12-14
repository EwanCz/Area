import type { ReactElement, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { AboutNodeKind } from '../../api/generated/areaApi.schemas'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu'
import { useBuilder } from './context'
import type { Place } from '../walk'
import { nextId, TRIGGER_ID, type Action } from './draft'
import { useFocusAfterChoice } from './focus'

interface MenuProps {
  /** The button that opens the menu. */
  children: ReactElement
}

/**
 * A menu of the nodes the server offers, grouped by service. Their names are
 * the server's, in English: marked so for a screen reader. The step chosen
 * opens in the panel, and the focus goes there rather than back to the button,
 * which the new step may have moved.
 */
function NodeMenu({
  children,
  kind,
  choose,
  extra,
}: MenuProps & {
  kind: AboutNodeKind
  /** Adds the step of the node, and returns its id. */
  choose: (type: string) => string
  /** More items after the nodes; `add` adds a step as choosing a node does. */
  extra?: (add: (choose: () => string) => void) => ReactNode
}) {
  const { catalog, select, focusPanel } = useBuilder()
  const focus = useFocusAfterChoice()
  const add = (adds: () => string) => {
    select(adds())
    focus.then(focusPanel)
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>{children}</DropdownMenuTrigger>
      <DropdownMenuContent onCloseAutoFocus={focus.onCloseAutoFocus}>
        {catalog.nodesOf(kind).map(({ service, nodes }) => (
          <DropdownMenuGroup key={service.id}>
            <DropdownMenuLabel>{service.name}</DropdownMenuLabel>
            {nodes.map((node) => (
              <DropdownMenuItem key={node.type} onSelect={() => add(() => choose(node.type))}>
                <span lang="en">{node.name}</span>
              </DropdownMenuItem>
            ))}
          </DropdownMenuGroup>
        ))}
        {extra?.(add)}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** The menu that picks the trigger of a draft that has none. */
export function TriggerMenu({ children }: MenuProps) {
  const { dispatch } = useBuilder()
  const choose = (nodeType: string) => {
    dispatch({ type: 'setTrigger', nodeType })
    return TRIGGER_ID
  }
  return (
    <NodeMenu kind="action" choose={choose}>
      {children}
    </NodeMenu>
  )
}

/**
 * The menu that adds a step at `index` of `place`: a reaction, or the
 * condition. The condition is offered at the end of the chain of a draft that
 * has none; anywhere else it stays in the menu, unavailable, with the reason,
 * so the user learns the rule where they meet it.
 */
export function AddMenu({ children, place, index }: MenuProps & { place: Place; index: number }) {
  const { t } = useTranslation()
  const { draft, dispatch, catalog } = useBuilder()
  const conditions = catalog.nodesOf('condition').flatMap((s) => s.nodes)
  /** Adds a step under the next free id, and returns it. */
  const adds = (action: (id: string) => Action) => {
    const id = nextId(draft)
    dispatch(action(id))
    return id
  }

  let refusal: string | undefined
  if (draft.condition !== undefined) {
    refusal = t('builder.condition.onlyOne')
  } else if (place !== 'chain' || index !== draft.reactions.length) {
    refusal = t('builder.condition.atEnd')
  }

  const conditionItems = (add: (choose: () => string) => void) =>
    conditions.length > 0 && (
      <>
        <DropdownMenuSeparator />
        {conditions.map((node) =>
          refusal === undefined ? (
            <DropdownMenuItem
              key={node.type}
              onSelect={() => add(() => adds((id) => ({ type: 'addCondition', id, nodeType: node.type })))}
            >
              <span lang="en">{node.name}</span>
            </DropdownMenuItem>
          ) : (
            // aria-disabled, not disabled: the item keeps the focus, so a screen
            // reader reads the reason with it.
            <DropdownMenuItem
              key={node.type}
              aria-disabled="true"
              className="flex-col items-start gap-0.5 text-muted-foreground"
              onSelect={(event) => event.preventDefault()}
            >
              <span lang="en">{node.name}</span>
              <span className="text-xs">{refusal}</span>
            </DropdownMenuItem>
          ),
        )}
      </>
    )

  return (
    <NodeMenu kind="reaction" choose={(nodeType) => adds((id) => ({ type: 'add', place, index, id, nodeType }))} extra={conditionItems}>
      {children}
    </NodeMenu>
  )
}
