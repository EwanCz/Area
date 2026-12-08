import { useState } from 'react'
import { RouterProvider } from 'react-router'
import { SWRConfig } from 'swr'
import { createAppRouter } from './router'

export function App() {
  const [router] = useState(createAppRouter)

  return (
    <SWRConfig>
      <RouterProvider router={router} />
    </SWRConfig>
  )
}
