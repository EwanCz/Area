import { createBrowserRouter, Navigate, type RouteObject } from 'react-router'
import { AuthLayout } from './auth/AuthLayout'
import { ConfirmPage } from './auth/ConfirmPage'
import { LoginPage } from './auth/LoginPage'
import { SignUpDonePage } from './auth/SignUpDonePage'
import { SignUpPage } from './auth/SignUpPage'
import { PlaceholderPage } from './pages/PlaceholderPage'
import { ServicesPage } from './services/ServicesPage'
import { GuestOnly } from './session/GuestOnly'
import { RequireSession } from './session/RequireSession'
import { homePath } from './session/returnPath'

export const routes: RouteObject[] = [
  {
    path: '/',
    element: <Navigate to={homePath} replace />,
  },
  {
    element: <AuthLayout />,
    children: [
      {
        element: <GuestOnly />,
        children: [
          { path: '/login', element: <LoginPage /> },
          { path: '/signup', element: <SignUpPage /> },
        ],
      },
      { path: '/signup/done', element: <SignUpDonePage /> },
      { path: '/confirm', element: <ConfirmPage /> },
    ],
  },
  {
    element: <RequireSession />,
    children: [
      {
        path: '/services',
        element: <ServicesPage />,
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
