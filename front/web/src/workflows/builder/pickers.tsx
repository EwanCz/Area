import type { ReactNode } from 'react'
import { AboutParamPicker } from '../../api/generated/areaApi.schemas'
import { RepositoryPicker } from './RepositoryPicker'

/** Writes the value chosen over the field; returns how to put the cursor after it, once the menu has closed. */
export type PickValue = (value: string) => () => void

/**
 * What the builder offers for the parameters whose declaration holds a
 * `picker` (back/openapi.yaml), by the identifier the server gives it. A map,
 * so that an identifier this client does not know, which a newer server may
 * send, offers nothing and leaves the field a text field.
 */
export const pickers: ReadonlyMap<string, (pick: PickValue) => ReactNode> = new Map([
  [AboutParamPicker.githubrepositories, (pick: PickValue) => <RepositoryPicker pick={pick} />],
])
