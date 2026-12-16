import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { StrictMode } from 'react'
import { createMemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { App } from '../App'
import i18n from '../i18n'
import { routes } from '../router'
import { anonymous, bodyOf, fakeServer, json, problem, renderApp, requestsOf, user } from '../test/app'

const accepted = () => new Response(null, { status: 202 })
const confirmed = () => new Response(null, { status: 204 })

describe('the page a confirmation link opens', () => {
  it('sends the token of the link and says the account is confirmed', async () => {
    const server = fakeServer({ 'GET /api/users/me': anonymous, 'POST /api/account-confirmations': confirmed })
    const router = renderApp('/confirm?token=ABC234')

    const heading = await screen.findByRole('heading', { level: 1, name: 'Account confirmed' })
    // The focus moves to the outcome, so a screen reader reads it.
    expect(heading).toHaveFocus()
    expect(bodyOf(server, requestsOf(server).indexOf('POST /api/account-confirmations'))).toEqual({ token: 'ABC234' })

    await userEvent.setup().click(screen.getByRole('link', { name: 'Log in' }))
    expect(router.state.location.pathname).toBe('/login')
  })

  it('sends the token once even when React mounts the page twice', async () => {
    const server = fakeServer({ 'GET /api/users/me': anonymous, 'POST /api/account-confirmations': confirmed })
    const router = createMemoryRouter(routes, { initialEntries: ['/confirm?token=ABC234'] })
    render(
      <StrictMode>
        <App router={router} swr={{ provider: () => new Map() }} />
      </StrictMode>,
    )

    expect(await screen.findByRole('heading', { level: 1, name: 'Account confirmed' })).toBeInTheDocument()
    expect(requestsOf(server).filter((r) => r === 'POST /api/account-confirmations')).toHaveLength(1)
  })

  it('says while it waits that it is confirming', async () => {
    let answer: (r: Response) => void = () => undefined
    fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/account-confirmations': () => new Promise<Response>((resolve) => (answer = resolve)),
    })
    renderApp('/confirm?token=ABC234')

    expect(await screen.findByRole('status')).toHaveTextContent('Confirming your account…')
    answer(confirmed())
    expect(await screen.findByRole('heading', { level: 1, name: 'Account confirmed' })).toBeInTheDocument()
  })

  it.each(['keyboard', 'mouse'])(
    'sends a link that no longer works to the page that asks for a new one, by %s',
    async (method) => {
      fakeServer({
        'GET /api/users/me': anonymous,
        'POST /api/account-confirmations': () => problem(404, 'confirmation.not_found'),
      })
      const router = renderApp('/confirm?token=USED')

      expect(await screen.findByRole('heading', { level: 1, name: 'This link no longer works' })).toBeInTheDocument()
      expect(
        screen.getByText('It is not valid, it was already used, it expired after 15 minutes, or a newer link replaced it.'),
      ).toBeInTheDocument()
      const typist = userEvent.setup()
      const link = screen.getByRole('link', { name: 'Get a new link' })
      if (method === 'keyboard') {
        await typist.tab()
        expect(link).toHaveFocus()
        await typist.keyboard('{Enter}')
      } else {
        await typist.click(link)
      }
      expect(router.state.location.pathname).toBe('/confirm/resend')
    },
  )

  it('says why it failed otherwise, and tries again on demand', async () => {
    let answer: () => Response | Promise<Response> = () => problem(500, 'server.internal')
    const server = fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/account-confirmations': () => answer(),
    })
    renderApp('/confirm?token=ABC234')

    expect(await screen.findByRole('alert')).toHaveTextContent('The server failed. Try again later.')
    let answerLater: (r: Response) => void = () => undefined
    answer = () => new Promise<Response>((resolve) => (answerLater = resolve))
    const typist = userEvent.setup()
    await typist.click(screen.getByRole('button', { name: 'Try again' }))

    // The button is gone while it confirms: the focus goes to the heading, not to the page.
    expect(screen.getByRole('heading', { level: 1, name: 'Confirm your account' })).toHaveFocus()
    answerLater(confirmed())
    expect(await screen.findByRole('heading', { level: 1, name: 'Account confirmed' })).toHaveFocus()
    expect(requestsOf(server).filter((r) => r === 'POST /api/account-confirmations')).toHaveLength(2)
  })

  it('reads in French', async () => {
    await i18n.changeLanguage('fr')
    fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/account-confirmations': () => problem(404, 'confirmation.not_found'),
    })
    renderApp('/confirm?token=USED')

    expect(await screen.findByRole('heading', { level: 1, name: 'Ce lien ne fonctionne plus' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Recevoir un nouveau lien' })).toBeInTheDocument()
  })
})

describe('asking for a new confirmation link', () => {
  it('sends the email typed, then says a link is on its way without saying whether the account exists', async () => {
    const server = fakeServer({ 'GET /api/users/me': anonymous, 'POST /api/confirmation-emails': accepted })
    renderApp('/confirm/resend')

    const typist = userEvent.setup()
    await typist.type(await screen.findByLabelText('Email'), ' bob@example.com {Enter}')

    expect(await screen.findByRole('status')).toHaveTextContent(
      'If this account still waits for a confirmation, a new link is on its way: at most one every 60 seconds.',
    )
    expect(bodyOf(server, requestsOf(server).indexOf('POST /api/confirmation-emails'))).toEqual({ email: 'bob@example.com' })
  })

  it('sends nothing for a value that is not an address, and says so under the field', async () => {
    const server = fakeServer({ 'GET /api/users/me': anonymous })
    renderApp('/confirm/resend')

    const typist = userEvent.setup()
    await typist.type(await screen.findByLabelText('Email'), 'bob')
    await typist.click(screen.getByRole('button', { name: 'Send the link' }))

    expect(screen.getByLabelText('Email')).toHaveAttribute('aria-invalid', 'true')
    expect(requestsOf(server)).toEqual(['GET /api/users/me'])
  })

  it('says when the server fails, and no link is promised', async () => {
    fakeServer({ 'GET /api/users/me': anonymous, 'POST /api/confirmation-emails': () => problem(500, 'server.internal') })
    renderApp('/confirm/resend')

    const typist = userEvent.setup()
    await typist.type(await screen.findByLabelText('Email'), 'bob@example.com')
    await typist.click(screen.getByRole('button', { name: 'Send the link' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('The server failed. Try again later.')
    expect(screen.getByRole('status')).toBeEmptyDOMElement()
  })

  it.each(['keyboard', 'mouse'])('sends a new link to the address of the sign-up from the page that follows it, by %s', async (method) => {
    const server = fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/users': () => json(201, { ...user, username: 'bob', email: 'bob@example.com', confirmed: false }),
      'POST /api/confirmation-emails': accepted,
    })
    renderApp('/signup')
    const typist = userEvent.setup()
    await typist.type(await screen.findByLabelText('Username'), 'bob')
    await typist.type(screen.getByLabelText('Email'), 'bob@example.com')
    await typist.type(screen.getByLabelText('Password'), 'password1')
    await typist.click(screen.getByRole('button', { name: 'Create the account' }))

    const resend = await screen.findByRole('button', { name: 'Send a new link' })
    if (method === 'keyboard') {
      // Tab from the top of the page until the button holds the focus.
      document.body.focus()
      for (let i = 0; i < 10 && document.activeElement !== resend; i++) {
        await typist.tab()
      }
      expect(resend).toHaveFocus()
      await typist.keyboard('{Enter}')
    } else {
      await typist.click(resend)
    }

    expect(await screen.findByRole('status')).toHaveTextContent('a new link is on its way')
    expect(bodyOf(server, requestsOf(server).indexOf('POST /api/confirmation-emails'))).toEqual({ email: 'bob@example.com' })
  })

  it('clears what the last request said when another one fails', async () => {
    let answer: () => Response = accepted
    fakeServer({ 'GET /api/users/me': anonymous, 'POST /api/confirmation-emails': () => answer() })
    renderApp('/confirm/resend')
    const typist = userEvent.setup()
    await typist.type(await screen.findByLabelText('Email'), 'bob@example.com')
    await typist.click(screen.getByRole('button', { name: 'Send the link' }))
    expect(await screen.findByRole('status')).toHaveTextContent('a new link is on its way: at most one every 60 seconds.')

    answer = () => problem(500, 'server.internal')
    await typist.click(screen.getByRole('button', { name: 'Send the link' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('The server failed. Try again later.')
    expect(screen.getByRole('status')).toBeEmptyDOMElement()
  })

  it('offers the page that asks for a link when the page after the sign-up does not know the address', async () => {
    fakeServer({ 'GET /api/users/me': anonymous })
    const router = renderApp('/signup/done')

    await userEvent.setup().click(await screen.findByRole('link', { name: 'Ask for a new link' }))
    expect(router.state.location.pathname).toBe('/confirm/resend')
  })

  it('leads from a login refused for an unconfirmed account to the page that asks for a link', async () => {
    fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/sessions': () => problem(403, 'auth.account_unconfirmed'),
    })
    const router = renderApp('/login')
    const typist = userEvent.setup()
    await typist.type(await screen.findByLabelText('Username'), 'bob')
    await typist.type(screen.getByLabelText('Password'), 'password1')
    await typist.click(screen.getByRole('button', { name: 'Log in' }))

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Confirm your account before logging in.')
    await typist.click(screen.getByRole('link', { name: 'Get a new confirmation link' }))
    await waitFor(() => expect(router.state.location.pathname).toBe('/confirm/resend'))
  })

  it('offers no link after a login refused for another reason', async () => {
    fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/sessions': () => problem(401, 'auth.invalid_credentials'),
    })
    renderApp('/login')
    const typist = userEvent.setup()
    await typist.type(await screen.findByLabelText('Username'), 'bob')
    await typist.type(screen.getByLabelText('Password'), 'wrong one')
    await typist.click(screen.getByRole('button', { name: 'Log in' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Wrong username or password.')
    expect(screen.queryByRole('link', { name: 'Get a new confirmation link' })).not.toBeInTheDocument()
  })
})
