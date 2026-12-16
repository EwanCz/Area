import { createBrowserRouter, Navigate, type RouteObject } from 'react-router'
import { AuthLayout } from './auth/AuthLayout'
import { ConfirmPage } from './auth/ConfirmPage'
import { LoginPage } from './auth/LoginPage'
import { ResendConfirmationPage } from './auth/ResendConfirmationPage'
import { SignUpDonePage } from './auth/SignUpDonePage'
import { SignUpPage } from './auth/SignUpPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { RouteErrorPage } from './pages/RouteErrorPage'
import { ServicesPage } from './services/ServicesPage'
import { GuestOnly } from './session/GuestOnly'
import { RequireSession } from './session/RequireSession'
import { homePath } from './session/returnPath'
import { EditWorkflowRoute, NewWorkflowRoute } from './workflows/builder/routes'
import { WorkflowPage } from './workflows/WorkflowPage'
import { WorkflowsPage } from './workflows/WorkflowsPage'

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
      { path: '/confirm/resend', element: <ResendConfirmationPage /> },
    ],
  },
  {
    element: <RequireSession />,
    children: [
      {
        // A page that fails shows its error inside the application, translated.
        errorElement: <RouteErrorPage />,
        children: [
          {
            path: '/services',
            element: <ServicesPage />,
          },
          {
            path: '/workflows',
            element: <WorkflowsPage />,
          },
          {
            path: '/workflows/:id',
            element: <WorkflowPage />,
          },
          {
            path: '/workflows/new',
            element: <NewWorkflowRoute />,
          },
          {
            // A key per workflow: going from one to another starts from its own draft.
            path: '/workflows/:id/edit',
            element: <EditWorkflowRoute />,
          },
        ],
      },
    ],
  },
  {
    path: '*',
    element: <NotFoundPage />,
  },
]

export const createAppRouter = () => createBrowserRouter(routes)
