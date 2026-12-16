import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { anonymous, bodyOf, fakeServer, json, problem, renderApp, requestsOf, user } from '../test/app'

async function fillAndSend(values: { username: string; email: string; password: string }) {
  const typist = userEvent.setup()
  await typist.type(await screen.findByLabelText('Username'), values.username)
  await typist.type(screen.getByLabelText('Email'), values.email)
  await typist.type(screen.getByLabelText('Password'), values.password)
  await typist.click(screen.getByRole('button', { name: 'Create the account' }))
}

const filled = { username: ' tristan ', email: 'tristan@example.com', password: 'correct horse' }

describe('SignUpPage', () => {
  it('shows the rule of each field before anything is sent', async () => {
    fakeServer({ 'GET /api/users/me': anonymous })
    renderApp('/signup')

    expect(await screen.findByLabelText('Username')).toHaveAccessibleDescription(
      '3 to 32 characters: letters, digits, _ . -',
    )
    expect(screen.getByLabelText('Email')).toHaveAccessibleDescription('One address, at most 254 characters.')
    expect(screen.getByLabelText('Password')).toHaveAccessibleDescription('8 to 64 characters.')
  })

  it('sends nothing while a field breaks its rule, and says which', async () => {
    const server = fakeServer({ 'GET /api/users/me': anonymous })
    renderApp('/signup')

    await fillAndSend({ ...filled, password: 'short' })

    const password = screen.getByLabelText('Password')
    expect(password).toHaveAccessibleDescription('Use 8 to 64 characters.')
    expect(password).toHaveAttribute('aria-invalid', 'true')
    expect(password).toHaveFocus()
    expect(requestsOf(server)).toEqual(['GET /api/users/me'])
  })

  it('sends exactly the three fields, trimmed, and says where the link went', async () => {
    const server = fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/users': () => json(201, { ...user, confirmed: false }),
    })
    const router = renderApp('/signup')

    await fillAndSend(filled)

    expect(await screen.findByRole('heading', { level: 1, name: 'Check your email' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/signup/done')
    expect(
      screen.getByText(
        'We sent a confirmation link to tristan@example.com. Open it within 15 minutes to confirm your account, then log in.',
      ),
    ).toBeInTheDocument()
    expect(bodyOf(server, 1)).toEqual({
      username: 'tristan',
      email: 'tristan@example.com',
      password: 'correct horse',
    })
  })

  it.each([
    ['user.username_taken', {}, 'Username', 'This username is already taken.'],
    ['user.email_taken', {}, 'Email', 'An account already uses this email.'],
    ['user.invalid', { errors: [{ field: 'password', detail: 'is 8 to 64 characters' }] }, 'Password', 'Use 8 to 64 characters.'],
    ['user.invalid', { errors: [{ field: 'email', detail: 'is not an address' }] }, 'Email', 'Enter one email address of at most 254 characters.'],
  ])('shows the refusal %s under the field it is about', async (code, extra, label, message) => {
    const status = code === 'user.invalid' ? 422 : 409
    fakeServer({
      'GET /api/users/me': anonymous,
      'POST /api/users': () => problem(status, code, extra),
    })
    renderApp('/signup')

    await fillAndSend(filled)

    const field = screen.getByLabelText(label)
    await waitFor(() => expect(field).toHaveAccessibleDescription(message))
    expect(field).toHaveAttribute('aria-invalid', 'true')
    expect(field).toHaveFocus()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.queryByText('English detail')).not.toBeInTheDocument()
  })

  it.each([
    ['a failure of the server', () => problem(500, 'server.internal'), 'The server failed. Try again later.'],
    ['a 422 about no field of the form', () => problem(422, 'user.invalid', { errors: [{ detail: 'x' }] }), 'A field does not follow its rule.'],
    ['no answer', () => Promise.reject(new TypeError('Failed to fetch')), 'The server cannot be reached. Check your connection and try again.'],
  ])('shows %s above the form', async (_case, answer, message) => {
    fakeServer({ 'GET /api/users/me': anonymous, 'POST /api/users': answer })
    renderApp('/signup')

    await fillAndSend(filled)

    expect(await screen.findByRole('alert')).toHaveTextContent(message)
    expect(screen.getByRole('button', { name: 'Create the account' })).toBeEnabled()
  })

  it('sends a logged-in user to the home page', async () => {
    fakeServer({ 'GET /api/users/me': () => json(200, user) })
    const router = renderApp('/signup')

    await waitFor(() => expect(router.state.location.pathname).toBe('/workflows'))
  })
})
