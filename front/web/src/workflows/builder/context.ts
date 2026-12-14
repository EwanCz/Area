import { createContext, useContext } from 'react'
import type { Connection, ProblemField } from '../../api/generated/areaApi.schemas'
import type { Catalog } from '../catalog'
import type { Action, Draft } from './draft'

/**
 * What every part of the builder reads and changes: the canvas's nodes, the
 * menus, the panel. The catalogue and the connections are read once, by the
 * page, rather than by each node as it appears.
 */
export interface Builder {
  draft: Draft
  dispatch: (action: Action) => void
  catalog: Catalog
  /** The user's connections; undefined until the server answered. */
  connections: Connection[] | undefined
  /** The step whose settings the panel shows. */
  selected: string | undefined
  select: (id: string) => void
  /** Moves the focus to the heading of the panel, once the step it shows is rendered. */
  focusPanel: () => void
  /** Takes a step out, and puts the focus on the canvas, since the element that had it goes with it. */
  remove: (id: string) => void
  /** What the server refused in a step, from the last save. */
  refusedIn: (id: string) => ProblemField[]
}

export const BuilderContext = createContext<Builder | undefined>(undefined)

export function useBuilder(): Builder {
  const builder = useContext(BuilderContext)
  if (builder === undefined) {
    throw new Error('useBuilder is used outside the builder')
  }
  return builder
}
