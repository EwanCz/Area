import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { updateWorkflow } from '../api/generated/workflows/workflows'
import type { Workflow } from '../api/generated/areaApi.schemas'
import { ErrorMessage } from '../components/ErrorMessage'
import { Switch } from '../components/ui/switch'

/** A change of state the server refused, to show next to the workflows. */
export interface SwitchFailure {
  name: string
  enabled: boolean
  error: unknown
}

interface Props {
  workflow: Workflow
  /** Receives the workflow as the server answered it once it applied the change. */
  applied: (workflow: Workflow) => unknown
  /** Receives what failed, or undefined when the user tries again. */
  failed: (failure: SwitchFailure | undefined) => void
}

/**
 * Turns a workflow on or off. It sends the state the user asked for, never
 * "the other one", so a request sent twice leaves the same state; and it shows
 * the state the server answered, so a refusal leaves the switch as it was.
 */
export function EnabledSwitch({ workflow, applied, failed }: Props) {
  const { t } = useTranslation()
  const [sending, setSending] = useState(false)

  // The switch asks only for the state it does not show: never the one in force.
  const set = async (enabled: boolean) => {
    if (sending) {
      return
    }
    failed(undefined)
    setSending(true)
    try {
      await applied(await updateWorkflow(workflow.id, { enabled }))
    } catch (error) {
      failed({ name: workflow.name, enabled, error })
    } finally {
      setSending(false)
    }
  }

  return (
    <Switch
      checked={workflow.enabled}
      // aria-disabled, not disabled: a disabled button loses the keyboard focus,
      // and the user would not hear the state the server answers.
      aria-disabled={sending}
      aria-label={t('workflows.enable', { name: workflow.name })}
      onCheckedChange={(enabled) => void set(enabled)}
    />
  )
}

/** Why the last change of state failed, or nothing. */
export function SwitchFailureMessage({ failure }: { failure: SwitchFailure | undefined }) {
  const { t } = useTranslation()
  if (failure === undefined) {
    return null
  }
  const prefix = t(failure.enabled ? 'workflows.enableFailed' : 'workflows.disableFailed', { name: failure.name })
  return <ErrorMessage error={failure.error} prefix={prefix} />
}
