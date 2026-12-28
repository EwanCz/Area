import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '../i18n'
import { anonymous, bodyOf, fakeServer, json, problem, renderApp, requestsOf, user } from '../test/app'
import { leaveFor } from './leaveFor'

vi.mock('./leaveFor', () => ({ leaveFor: vi.fn() }))

const service = (id: string, name: string, auth = 'oauth2') => ({ id, name, description: `What ${name} is`, auth, nodes: [] })
const about = () =>
  json(200, { version: '1.0', services: [service('core', 'Core', 'none'), service('github', 'GitHub'), service('gmail', 'Gmail')] })
const connected = (id: string) => ({ service: id, status: 'connected', connectedAt: '2026-12-11T10:00:00Z' })
const broken = (id: string, reason: string) => ({ ...connected(id), status: 'broken', reason })
const listOf = (...items: object[]) => () => json(200, { items })

type Handlers = Parameters<typeof fakeServer>[0]
const serve = (handlers: Handlers = {}) =>
  fakeServer({
    'GET /api/users/me': () => json(200, user),
    'GET /api/about.json': about,
    'GET /api/connections': listOf(),
    ...handlers,
  })

const cardOf = async (name: string) => {
  const card = (await screen.findByRole('heading', { level: 2, name })).closest('li')
  if (card === null) throw new Error(`no card for ${name}`)
  return within(card)
}
const click = async (name: string) => userEvent.setup().click(await screen.findByRole('button', { name }))

beforeEach(() => vi.mocked(leaveFor).mockClear())
afterEach(() => sessionStorage.clear())

describe('ServicesPage', () => {
  it('lists the services of the server that need an account, with what the user connected', async () => {
    serve({ 'GET /api/connections': listOf(connected('github')) })
    renderApp('/services')

    const github = await cardOf('GitHub')
    expect(github.getByText('Connected')).toBeInTheDocument()
    expect(github.getByText('Connected on December 11, 2026.')).toBeInTheDocument()
    expect(github.getAllByRole('button').map((b) => b.textContent)).toEqual(['Disconnect'])
    const gmail = await cardOf('Gmail')
    expect(gmail.getByText('Not connected')).toBeInTheDocument()
    expect(gmail.getAllByRole('button').map((b) => b.textContent)).toEqual(['Connect'])
    expect(screen.queryByText('Core')).not.toBeInTheDocument()
  })

  it('shows a service the client has no translation for as the server describes it', async () => {
    serve({ 'GET /api/about.json': () => json(200, { version: '1.0', services: [service('discord', 'Discord')] }) })
    renderApp('/services')
    expect((await cardOf('Discord')).getByText('What Discord is')).toBeInTheDocument()
  })

  it('says so when the server offers no service to connect', async () => {
    serve({ 'GET /api/about.json': () => json(200, { version: '1.0', services: [service('core', 'Core', 'none')] }) })
    renderApp('/services')
    expect(await screen.findByText('This server offers no service to connect.')).toBeInTheDocument()
  })

  it.each([
    ['connection.refresh_refused', "You removed AREA's access, or it ended at the provider. Reconnect to run your workflows again."],
    ['connection.expired', "AREA's access has expired. Reconnect to run your workflows again."],
    ['connection.scopes_reduced', 'AREA lost some of the permissions it needs. Reconnect and allow them all to run your workflows again.'],
    ['connection.token_refused', "The service refused AREA's access, which you probably removed there. Reconnect to run your workflows again."],
    ['connection.webhook_deleted', "The channel's webhook was deleted at Discord. Reconnect to choose a channel and run your workflows again."],
    ['connection.webhook_refused', "Discord refused the channel's webhook. Reconnect to choose a channel and run your workflows again."],
    ['services.title', 'The connection stopped working. Reconnect to run your workflows again.'],
  ])('shows a broken connection with the reason %s, and offers to reconnect', async (reason, text) => {
    const server = serve({
      'GET /api/connections': listOf(broken('gmail', reason)),
      'POST /api/connections': () => json(202, { authorizationUrl: 'https://provider.example/consent' }),
    })
    renderApp('/services')

    const gmail = await cardOf('Gmail')
    expect(gmail.getByText('Not working')).toBeInTheDocument()
    expect(gmail.getByText(text)).toBeInTheDocument()
    expect(gmail.getByRole('button', { name: 'Disconnect Gmail' })).toBeEnabled()
    await click('Reconnect Gmail')
    await waitFor(() => expect(leaveFor).toHaveBeenCalledWith('https://provider.example/consent'))
    expect(bodyOf(server, requestsOf(server).indexOf('POST /api/connections'))).toEqual({ service: 'gmail' })
  })

  it('sends the browser to the provider, and lets the user try again if they come back', async () => {
    serve({ 'POST /api/connections': () => json(202, { authorizationUrl: 'https://provider.example/consent' }) })
    renderApp('/services')

    await click('Connect GitHub')

    await waitFor(() => expect(leaveFor).toHaveBeenCalledExactlyOnceWith('https://provider.example/consent'))
    expect(screen.getByRole('button', { name: 'Connect GitHub' })).toBeDisabled()
    act(() => void window.dispatchEvent(new Event('pageshow')))
    expect(screen.getByRole('button', { name: 'Connect GitHub' })).toBeEnabled()
  })

  it('comes back to the services page from a connection started here, whatever draft the builder kept before', async () => {
    sessionStorage.setItem(
      'area.builder.draft',
      JSON.stringify({ path: '/workflows/new', service: 'github', draft: { name: 'Kept', reactions: [] } }),
    )
    const server = serve({ 'POST /api/connections': () => json(202, { authorizationUrl: 'https://provider.example/consent' }) })
    const page = renderApp('/services')
    await click('Connect GitHub')
    await waitFor(() => expect(leaveFor).toHaveBeenCalledOnce())
    server.mockRestore()
    serve({ 'GET /api/connections': listOf(connected('github')) })
    page.dispose()
    document.body.innerHTML = ''

    const back = renderApp('/services?service=github')
    expect(await screen.findByText('GitHub is connected.')).toBeInTheDocument()
    expect(back.state.location.pathname).toBe('/services')
  })

  it('says why a connection cannot start, and stays', async () => {
    serve({ 'POST /api/connections': () => problem(422, 'connection.service_unknown') })
    renderApp('/services')

    await click('Connect GitHub')

    expect(await screen.findByRole('alert')).toHaveTextContent('This service cannot be connected on this server.')
    expect(leaveFor).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: 'Connect GitHub' })).toBeEnabled()
  })

  it.each([
    ['connection.consent_refused', 'You refused the access.'],
    ['connection.state_invalid', 'The request expired or was already used. Try again.'],
    ['connection.scopes_missing', 'Some permissions were left out. Try again and allow them all.'],
    ['connection.failed', 'Something went wrong. Try again later.'],
    ['anything', 'Something went wrong. Try again later.'],
  ])('tells a user back from the provider with %s what happened', async (code, text) => {
    serve()
    renderApp(`/services?service=github&error=${code}`)
    expect(await screen.findByRole('alert')).toHaveTextContent(`GitHub was not connected. ${text}`)
  })

  it('tells a user back from the provider that the service is connected', async () => {
    serve({ 'GET /api/connections': listOf(connected('github')) })
    renderApp('/services?service=github')
    expect(await screen.findByText('GitHub is connected.')).toBeInTheDocument()
  })

  it.each(['/services?service=github', '/services?service=nope', '/services?service=nope&error=x'])(
    'does not believe the address %s',
    async (entry) => {
      serve()
      renderApp(entry)
      await cardOf('GitHub')
      expect(screen.queryByText(/is connected\./)).not.toBeInTheDocument()
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    },
  )

  it('brings back a user who must log in again with what the provider answered', async () => {
    let loggedIn = false
    serve({
      'GET /api/users/me': () => (loggedIn ? json(200, user) : anonymous()),
      'POST /api/sessions': () => {
        loggedIn = true
        return json(201, { user, expiresAt: '2026-12-16T10:00:00Z' })
      },
    })
    renderApp('/services?service=github&error=connection.consent_refused')
    const typist = userEvent.setup()
    await typist.type(await screen.findByLabelText('Username'), 'tristan')
    await typist.type(screen.getByLabelText('Password'), 'correct horse')
    await typist.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('You refused the access.')
  })

  it('disconnects only once the user confirmed', async () => {
    const server = serve({
      'GET /api/connections': listOf(connected('github'), connected('gmail')),
      'DELETE /api/connections/github': () => new Response(null, { status: 204 }),
    })
    const router = renderApp('/services?service=gmail')

    await click('Disconnect GitHub')
    const dialog = await screen.findByRole('alertdialog', { name: 'Disconnect GitHub?' })
    expect(dialog).toHaveAccessibleDescription(
      'AREA loses access to your account. The workflows that use GitHub stop until you connect it again.',
    )
    expect(requestsOf(server)).not.toContain('DELETE /api/connections/github')
    await userEvent.setup().click(within(dialog).getByRole('button', { name: 'Disconnect' }))

    expect(await screen.findByText('GitHub is disconnected.')).toBeInTheDocument()
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Connect GitHub' })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Disconnect Gmail' })).toBeInTheDocument()
    expect(router.state.location.search).toBe('')
    await waitFor(() => expect(screen.getByRole('heading', { name: 'GitHub' })).toHaveFocus())
  })

  it.each([
    ['Cancel', (dialog: HTMLElement) => userEvent.setup().click(within(dialog).getByRole('button', { name: 'Cancel' }))],
    ['Escape', () => userEvent.setup().keyboard('{Escape}')],
  ])('disconnects nothing on %s, and gives the focus back', async (_case, leave) => {
    const server = serve({ 'GET /api/connections': listOf(connected('github')) })
    renderApp('/services')

    await click('Disconnect GitHub')
    await leave(await screen.findByRole('alertdialog'))

    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
    expect(requestsOf(server)).not.toContain('DELETE /api/connections/github')
    await waitFor(() => expect(screen.getByRole('button', { name: 'Disconnect GitHub' })).toHaveFocus())
  })

  it('keeps the service connected and says why when disconnecting fails', async () => {
    serve({
      'GET /api/connections': listOf(connected('github')),
      'DELETE /api/connections/github': () => problem(500, 'server.internal'),
    })
    renderApp('/services')

    await click('Disconnect GitHub')
    const dialog = await screen.findByRole('alertdialog')
    await userEvent.setup().click(within(dialog).getByRole('button', { name: 'Disconnect' }))

    expect(await within(dialog).findByRole('alert')).toHaveTextContent('The server failed. Try again later.')
    await userEvent.setup().click(within(dialog).getByRole('button', { name: 'Cancel' }))
    expect((await cardOf('GitHub')).getByText('Connected')).toBeInTheDocument()
  })

  it.each(['GET /api/about.json', 'GET /api/connections'])('shows no service when %s fails, and loads them on retry', async (request) => {
    let failing = true
    const answers = { 'GET /api/about.json': about, 'GET /api/connections': listOf() }
    serve({
      [request]: () => (failing ? problem(500, 'server.internal') : answers[request as keyof typeof answers]()),
    })
    renderApp('/services')

    expect(await screen.findByRole('alert')).toHaveTextContent('The server failed. Try again later.')
    expect(screen.queryByRole('button', { name: 'Connect GitHub' })).not.toBeInTheDocument()
    failing = false
    await click('Try again')
    expect(await screen.findByRole('button', { name: 'Connect GitHub' })).toBeInTheDocument()
  })

  it('never shows the services of one user to the next one', async () => {
    let loggedIn = true
    let asked = 0
    serve({
      'GET /api/users/me': () => (loggedIn ? json(200, user) : anonymous()),
      // The second user's list never comes: what shows is what the cache held.
      'GET /api/connections': () => (++asked === 1 ? listOf(connected('github'))() : new Promise<Response>(() => {})),
      'DELETE /api/sessions/current': () => {
        loggedIn = false
        return new Response(null, { status: 204 })
      },
      'POST /api/sessions': () => {
        loggedIn = true
        return json(201, { user: { ...user, username: 'other' }, expiresAt: '2026-12-16T10:00:00Z' })
      },
    })
    const router = renderApp('/services')
    await screen.findByRole('button', { name: 'Disconnect GitHub' })
    await click('Log out')
    const typist = userEvent.setup()
    await typist.type(await screen.findByLabelText('Username'), 'other')
    await typist.type(screen.getByLabelText('Password'), 'correct horse')
    await typist.click(screen.getByRole('button', { name: 'Log in' }))
    await screen.findByRole('heading', { level: 1, name: 'Workflows' })
    await act(() => router.navigate('/services'))

    expect(await screen.findByText('Loading…')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Disconnect GitHub' })).not.toBeInTheDocument()
  })

  it('renders in French', async () => {
    await i18n.changeLanguage('fr')
    serve({ 'GET /api/connections': listOf(connected('github')) })
    renderApp('/services')
    const github = await cardOf('GitHub')
    expect(github.getByText('Les pull requests et les issues de vos dépôts.')).toBeInTheDocument()
    expect(github.getByText('Connecté le 11 décembre 2026.')).toBeInTheDocument()
  })
})
