import { useTranslation } from 'react-i18next'
import type { WorkflowBlock, WorkflowBlockReason } from '../api/generated/areaApi.schemas'

// One entry per member of WorkflowBlockReason: a reason the contract adds fails the build here.
const reasonKeys: Record<WorkflowBlockReason, string> = {
  'connection.missing': 'workflows.blocked.missing',
  'connection.broken': 'workflows.blocked.broken',
}

/** Why an enabled workflow would not run: one line per service that blocks it. */
export function Blockers({ blocks, serviceName }: { blocks: WorkflowBlock[]; serviceName: (id: string) => string }) {
  const { t } = useTranslation()
  return blocks.map((block) => (
    <p key={block.service} className="text-sm text-destructive">
      {t(reasonKeys[block.reason], { service: serviceName(block.service) })}
    </p>
  ))
}
