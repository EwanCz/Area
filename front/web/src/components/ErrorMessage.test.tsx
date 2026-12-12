import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ProblemCode } from '../api/generated/areaApi.schemas'
import { ApiError, readProblem } from '../api/problem'
import i18n from '../i18n'
import { ErrorMessage } from './ErrorMessage'

describe('ErrorMessage', () => {
  it('renders nothing when error is null or undefined', () => {
    const { container, rerender } = render(<ErrorMessage error={null} />)
    expect(container).toBeEmptyDOMElement()

    rerender(<ErrorMessage error={undefined} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('translates a dotted code of the contract in the active language', async () => {
    const response = new Response(
      JSON.stringify({
        status: 409,
        code: 'user.username_taken',
        detail: 'Raw server detail that must not be shown',
      }),
      { status: 409 },
    )
    const error = new ApiError(409, await readProblem(response))

    const { rerender } = render(<ErrorMessage error={error} />)
    expect(screen.getByRole('alert')).toHaveTextContent('This username is already taken.')
    expect(screen.getByRole('alert')).not.toHaveTextContent('Raw server detail')

    await i18n.changeLanguage('fr')
    rerender(<ErrorMessage error={error} />)
    expect(screen.getByRole('alert')).toHaveTextContent("Ce nom d'utilisateur est déjà pris.")
  })

  it.each(['en', 'fr'])('has a %s translation for every code of the contract', (language) => {
    for (const code of Object.values(ProblemCode)) {
      expect(i18n.exists(`errors.codes.${code}`, { lng: language }), code).toBe(true)
    }
  })

  it('falls back to the generic status message when the code is absent or outside the contract', async () => {
    const outside = new Response(JSON.stringify({ code: 'user' }), { status: 409 })
    const { rerender } = render(
      <ErrorMessage error={new ApiError(409, await readProblem(outside))} />,
    )
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The server could not complete the request (error 409). Try again later.',
    )

    rerender(<ErrorMessage error={new ApiError(500, { title: 'Internal Server Error' })} />)
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The server could not complete the request (error 500). Try again later.',
    )
  })

  it('renders the network error message for fetch TypeErrors', () => {
    render(<ErrorMessage error={new TypeError('Failed to fetch')} />)

    expect(screen.getByRole('alert')).toHaveTextContent(
      'The server cannot be reached. Check your connection and try again.',
    )
  })

  it('renders the unexpected error message for non-API errors without leaking their message', () => {
    render(<ErrorMessage error={new Error('Internal implementation failure')} />)

    const alert = screen.getByRole('alert')
    expect(alert).toHaveTextContent('Something went wrong. Try again later.')
    expect(alert).not.toHaveTextContent('Internal implementation failure')
  })
})
