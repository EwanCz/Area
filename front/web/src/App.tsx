import { useState } from 'react'
import { RouterProvider } from 'react-router'
import { SWRConfig, type SWRConfiguration } from 'swr'
import { createAppRouter } from './router'
import { SessionProvider } from './session/SessionProvider'

type Router = ReturnType<typeof createAppRouter>

/** The client; tests give it a memory router and a cache of their own. */
export function App({ router: given, swr }: { router?: Router; swr?: SWRConfiguration }) {
  const [router] = useState(() => given ?? createAppRouter())

  return (
    <SWRConfig value={swr}>
      <SessionProvider>
        <RouterProvider router={router} />
      </SessionProvider>
    </SWRConfig>
  )
}
