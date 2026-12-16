import { lazy, Suspense } from 'react'
import { Loading } from '../../components/Loading'

// The builder and its canvas library load apart, when first opened: the other
// pages never need them. Meanwhile the page around it is shown, saying so.
const BuilderPage = lazy(async () => ({ default: (await import('./BuilderPage')).BuilderPage }))
const EditBuilderPage = lazy(async () => ({ default: (await import('./BuilderPage')).EditBuilderPage }))

/** `/workflows/new`. */
export function NewWorkflowRoute() {
  return (
    <Suspense fallback={<Loading />}>
      <BuilderPage />
    </Suspense>
  )
}

/** `/workflows/:id/edit`. */
export function EditWorkflowRoute() {
  return (
    <Suspense fallback={<Loading />}>
      <EditBuilderPage />
    </Suspense>
  )
}
