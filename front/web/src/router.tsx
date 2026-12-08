import { createBrowserRouter, Navigate, type RouteObject } from 'react-router'
import { PlaceholderPage } from './pages/PlaceholderPage'
import { RequireSession } from './session/RequireSession'

export const routes: RouteObject[] = [
  {
    path: '/',
    element: <Navigate to="/workflows" replace />,
  },
  {
    path: '/login',
    element: <PlaceholderPage titleKey="pages.login.title" />,
  },
  {
    path: '/signup',
    element: <PlaceholderPage titleKey="pages.signup.title" />,
  },
  {
    element: <RequireSession />,
    children: [
      {
        path: '/services',
        element: <PlaceholderPage titleKey="pages.services.title" />,
      },
      {
        path: '/workflows',
        element: <PlaceholderPage titleKey="pages.workflows.title" />,
      },
    ],
  },
  {
    path: '*',
    element: <PlaceholderPage titleKey="pages.notFound.title" />,
  },
]

export const createAppRouter = () => createBrowserRouter(routes)
