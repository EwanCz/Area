import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import i18n from './i18n'
import en from './i18n/locales/en.json'
import fr from './i18n/locales/fr.json'
import { anonymous, fakeServer, json, problem, renderApp, requestsOf, user } from './test/app'

// What /workflows asks for once the session is known: no workflow, no service.
const home = {
  'GET /api/workflows?limit=20&offset=0': () => json(200, { items: [], total: 0 }),
  'GET /api/about.json': () => json(200, { version: '1.0', services: [] }),
}

const keysOf = (tree: object, prefix = ''): string[] =>
  Object.entries(tree).flatMap(([key, value]: [string, unknown]) =>
    typeof value === 'object' && value !== null ? keysOf(value, `${prefix}${key}.`) : [`${prefix}${key}`],
  )

describe('routing and the session', () => {
  it.each([
    ['/login', 'Log in'],
    ['/signup', 'Sign up'],
    ['/signup/done', 'Account created'],
  ])('renders the public page %s without a session', async (path, heading) => {
    fakeServer({ 'GET /api/users/me': anonymous })
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: heading })).toBeInTheDocument()
  })

  it.each([
    ['/services', '/services'],
    ['/workflows?status=active#list', '/workflows?status=active#list'],
    ['/', '/workflows'],
  ])('sends %s to /login with from=%s when the server answers 401', async (entry, from) => {
    fakeServer({ 'GET /api/users/me': anonymous })
    const router = renderApp(entry)

    await waitFor(() => expect(router.state.location.pathname).toBe('/login'))
    expect(router.state.location.state).toEqual({ from })
  })

  it('renders a protected page with the user of the session', async () => {
    fakeServer({ 'GET /api/users/me': () => json(200, user), ...home })
    renderApp('/workflows')

    expect(await screen.findByRole('heading', { level: 1, name: 'Workflows' })).toBeInTheDocument()
    expect(screen.getByText('Logged in as tristan')).toBeInTheDocument()
  })

  it('sends the user to /login once the server says the session ended, despite the user SWR kept', async () => {
    let expired = false
    fakeServer({ 'GET /api/users/me': () => (expired ? anonymous() : json(200, user)), ...home })
    const router = renderApp('/workflows')
    expect(await screen.findByText('Logged in as tristan')).toBeInTheDocument()

    expired = true
    window.dispatchEvent(new Event('focus'))

    await waitFor(() => expect(router.state.location.pathname).toBe('/login'))
  })

  it('does not ask again after a 401, which is an answer', async () => {
    const server = fakeServer({ 'GET /api/users/me': anonymous })
    renderApp('/login')
    await screen.findByRole('heading', { level: 1, name: 'Log in' })

    // renderApp retries another failure within 30 ms (errorRetryInterval 10 ms).
    await new Promise((resolve) => setTimeout(resolve, 200))

    expect(requestsOf(server)).toEqual(['GET /api/users/me'])
  })

  it('asks again after a failure of the server', async () => {
    let calls = 0
    fakeServer({
      'GET /api/users/me': () => (++calls === 1 ? problem(500, 'server.internal') : json(200, user)),
      ...home,
    })
    renderApp('/workflows')

    expect(await screen.findByText('Logged in as tristan')).toBeInTheDocument()
  })

  it('keeps the user on the page and offers to retry when the server fails, instead of logging out', async () => {
    let failing = true
    fakeServer({
      'GET /api/users/me': () => (failing ? problem(500, 'server.internal') : json(200, user)),
      ...home,
    })
    const router = renderApp('/workflows')

    expect(await screen.findByRole('alert')).toHaveTextContent('The server failed. Try again later.')
    expect(router.state.location.pathname).toBe('/workflows')

    failing = false
    await userEvent.setup().click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Workflows' })).toBeInTheDocument()
  })

  it('logs out, then a protected page asks to log in again', async () => {
    let loggedIn = true
    const server = fakeServer({
      'GET /api/users/me': () => (loggedIn ? json(200, user) : anonymous()),
      ...home,
      'DELETE /api/sessions/current': () => {
        loggedIn = false
        return new Response(null, { status: 204 })
      },
    })
    const router = renderApp('/workflows')

    await userEvent.setup().click(await screen.findByRole('button', { name: 'Log out' }))

    expect(await screen.findByRole('heading', { level: 1, name: 'Log in' })).toBeInTheDocument()
    expect(router.state.location.state).toBeNull()
    expect(requestsOf(server)).toContain('DELETE /api/sessions/current')

    await router.navigate('/workflows')
    await waitFor(() => expect(router.state.location.pathname).toBe('/login'))
  })

  it('keeps the user logged in and says why when logging out fails', async () => {
    fakeServer({
      'GET /api/users/me': () => json(200, user),
      ...home,
      'DELETE /api/sessions/current': () => problem(500, 'server.internal'),
    })
    const router = renderApp('/workflows')

    await userEvent.setup().click(await screen.findByRole('button', { name: 'Log out' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('The server failed. Try again later.')
    expect(router.state.location.pathname).toBe('/workflows')
    expect(screen.getByRole('button', { name: 'Log out' })).toBeEnabled()
  })

  it.each([
    ['/confirm?token=abc', 'Confirming an account through its link is not available yet.'],
    ['/confirm', 'This confirmation link is incomplete. Open the whole link from the email.'],
    ['/confirm?token=', 'This confirmation link is incomplete. Open the whole link from the email.'],
  ])('says on %s why it cannot confirm, without calling the server', async (path, message) => {
    const server = fakeServer({ 'GET /api/users/me': anonymous })
    renderApp(path)

    expect(await screen.findByText(message)).toBeInTheDocument()
    expect(requestsOf(server)).toEqual(['GET /api/users/me'])
  })

  it('renders the not found page for an unknown route', async () => {
    fakeServer({ 'GET /api/users/me': anonymous })
    renderApp('/unknown-screen')
    expect(await screen.findByRole('heading', { level: 1, name: 'Page not found' })).toBeInTheDocument()
  })

  it('renders the screens in French', async () => {
    await i18n.changeLanguage('fr')
    fakeServer({ 'GET /api/users/me': anonymous })
    renderApp('/signup')
    expect(await screen.findByRole('heading', { level: 1, name: 'Inscription' })).toBeInTheDocument()
    expect(screen.getByLabelText('Mot de passe')).toHaveAccessibleDescription('8 à 64 caractères.')
  })

  it('has the same keys in both languages', () => {
    expect(keysOf(fr).sort()).toEqual(keysOf(en).sort())
  })
})
