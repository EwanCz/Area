import { render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider, useLocation } from 'react-router'
import { describe, expect, it } from 'vitest'
import i18n from './i18n'
import { routes } from './router'
import type { LoginRedirectState } from './session/RequireSession'
import { SessionContext, type SessionStatus } from './session/session'

function renderAt(path: string, session?: SessionStatus) {
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  const element =
    session === undefined ? (
      <RouterProvider router={router} />
    ) : (
      <SessionContext value={session}>
        <RouterProvider router={router} />
      </SessionContext>
    )
  render(element)
  return router
}

describe('App routing and RequireSession', () => {
  it.each([
    ['/login', 'Log in'],
    ['/signup', 'Sign up'],
  ])('renders public route %s without a session', (path, heading) => {
    renderAt(path)
    expect(screen.getByRole('heading', { level: 1, name: heading })).toBeInTheDocument()
  })

  it('redirects a protected route to /login by default and preserves query and hash', () => {
    let observedState: unknown
    function LoginSpy() {
      observedState = useLocation().state
      return <h1>Login Spy</h1>
    }

    const spyRoutes = routes.map((route) =>
      route.path === '/login' ? { ...route, element: <LoginSpy /> } : route,
    )
    const router = createMemoryRouter(spyRoutes, {
      initialEntries: ['/workflows?status=active#list'],
    })

    render(<RouterProvider router={router} />)

    expect(router.state.location.pathname).toBe('/login')
    expect(screen.getByRole('heading', { level: 1, name: 'Login Spy' })).toBeInTheDocument()
    expect(observedState).toEqual({
      from: '/workflows?status=active#list',
    } satisfies LoginRedirectState)
  })

  it.each([
    ['/services', '/services'],
    ['/workflows', '/workflows'],
    ['/', '/workflows'],
  ])('redirects %s to /login when anonymous with from=%s', (entry, expectedFrom) => {
    const router = renderAt(entry, 'anonymous')
    expect(router.state.location.pathname).toBe('/login')
    expect(router.state.location.state).toEqual({ from: expectedFrom })
  })

  it.each([
    ['/workflows', '/workflows', 'Workflows'],
    ['/services', '/services', 'Services'],
    ['/', '/workflows', 'Workflows'],
  ])('renders %s at %s when authenticated', (entry, expectedPath, heading) => {
    const router = renderAt(entry, 'authenticated')
    expect(router.state.location.pathname).toBe(expectedPath)
    expect(screen.getByRole('heading', { level: 1, name: heading })).toBeInTheDocument()
  })

  it('renders the not found page for an unknown route', () => {
    renderAt('/unknown-screen')
    expect(screen.getByRole('heading', { level: 1, name: 'Page not found' })).toBeInTheDocument()
  })

  it('translates route headings in French', async () => {
    await i18n.changeLanguage('fr')
    renderAt('/signup')
    expect(screen.getByRole('heading', { level: 1, name: 'Inscription' })).toBeInTheDocument()
  })
})
