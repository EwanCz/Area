import type { ReactNode } from 'react'

/** A box that says something went wrong, announced as soon as it appears. */
export function Alert({ children }: { children: ReactNode }) {
  return (
    <div role="alert" className="rounded-md border border-destructive/50 bg-destructive/10 px-3 py-2 text-sm">
      {children}
    </div>
  )
}
