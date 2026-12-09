import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { anonymous, bodyOf, fakeServer, json, problem, renderApp, requestsOf, user } from '../test/app'

const session = { user, expiresAt: '2026-12-16T10:00:00Z' }

async function logIn(username = 'tristan', password = 'correct horse') {
  const typist = userEvent.setup()
  await typist.type(await screen.findByLabelText('Username'), username)
  await typist.type(screen.getByLabelText('Password'), password)
  await typist.click(screen.getByRole('button', { name: 'Log in' }))
}

describe('LoginPage', () => {
  it.each([
    ['the page the user was sent away from', { pathname: '/login', state: { from: '/services?tab=github#list' } }, '/services', '?tab=github', '#list'],
    ['the home page without a return path', '/login', '/workflows', '', ''],
    ['the home page instead of another site', { pathname: '/login', state: { from: '//evil.example/x' } }, '/workflows', '', ''],
    ['the home page instead of a backslash path', { pathname: '/login', state: { from: '/\\evil.example' } }, '/workflows', '', ''],
  ])('opens the session and goes back to %s', async (_case, entry, pathname, search, hash) => {
    let loggedIn = false
    const server = fakeServer({
      'GET /api/users/me': () => (loggedIn ? json(200, user) : anonymous()),
      'POST /api/sessions': () => {
        loggedIn = true
        return json(201, session)
      },
    })
    const router = renderApp(entry)

    await logIn()

    await waitFor(() => expect(router.state.location.pathname).toBe(pathname))
    expect(router.state.location.search).toBe(search)
    expect(router.state.location.hash).toBe(hash)
    expect(await screen.findByText('Logged in as tristan')).toBeInTheDocument()
    expect(bodyOf(server, 1)).toEqual({ username: 'tristan', password: 'correct horse' })
  })

  it('shows the same message whether the username is unknown or the password wrong', async () => {
    fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/sessions': () => problem(401, 'auth.invalid_credentials'),
    })
    const router = renderApp('/login')

    await logIn('nobody', 'wrong password')

    expect(await screen.findByRole('alert')).toHaveTextContent('Wrong username or password.')
    expect(router.state.location.pathname).toBe('/login')
    expect(screen.queryByRole('link', { name: 'How to confirm it' })).not.toBeInTheDocument()
  })

  it('tells an unconfirmed account to confirm it first', async () => {
    fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/sessions': () => problem(403, 'auth.account_unconfirmed'),
    })
    renderApp('/login')

    await logIn()

    expect(await screen.findByRole('alert')).toHaveTextContent('Confirm your account before logging in.')
    expect(screen.getByRole('link', { name: 'How to confirm it' })).toHaveAttribute('href', '/signup/done')
  })

  it('asks for both fields before sending', async () => {
    const server = fakeServer({ 'GET /api/users/me': anonymous })
    renderApp('/login')

    await userEvent.setup().click(await screen.findByRole('button', { name: 'Log in' }))

    expect(screen.getByLabelText('Username')).toHaveAccessibleDescription('Enter your username.')
    expect(screen.getByLabelText('Password')).toHaveAccessibleDescription('Enter your password.')
    expect(requestsOf(server)).toEqual(['GET /api/users/me'])
  })
})
