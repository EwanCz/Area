import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ApiError } from '../api/problem'
import i18n from '../i18n'
import en from '../i18n/locales/en.json'
import fr from '../i18n/locales/fr.json'
import { ErrorMessage } from './ErrorMessage'

describe('ErrorMessage', () => {
  afterEach(() => {
    i18n.addResourceBundle('en', 'translation', structuredClone(en), false, true)
    i18n.addResourceBundle('fr', 'translation', structuredClone(fr), false, true)
  })

  it('renders nothing when error is null or undefined', () => {
    const { container, rerender } = render(<ErrorMessage error={null} />)
    expect(container).toBeEmptyDOMElement()

    rerender(<ErrorMessage error={undefined} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('translates a known problem code in the active language', async () => {
    i18n.addResource('en', 'translation', 'errors.codes.INVALID_CREDENTIALS', 'Wrong email or password.')
    i18n.addResource('fr', 'translation', 'errors.codes.INVALID_CREDENTIALS', 'Email ou mot de passe incorrect.')

    const error = new ApiError(401, {
      title: 'Unauthorized',
      detail: 'Raw server detail that must not be shown',
      code: 'INVALID_CREDENTIALS',
    })

    const { rerender } = render(<ErrorMessage error={error} />)
    expect(screen.getByRole('alert')).toHaveTextContent('Wrong email or password.')

    await i18n.changeLanguage('fr')
    rerender(<ErrorMessage error={error} />)
    expect(screen.getByRole('alert')).toHaveTextContent('Email ou mot de passe incorrect.')
  })

  it('falls back to the generic status message when the code is unknown or absent', () => {
    const unknownCode = new ApiError(409, {
      title: 'Conflict',
      detail: 'Email already exists',
      code: 'UNMAPPED_CODE',
    })
    const { rerender } = render(<ErrorMessage error={unknownCode} />)
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The server could not complete the request (error 409). Try again later.',
    )

    const noCode = new ApiError(500, { title: 'Internal Server Error' })
    rerender(<ErrorMessage error={noCode} />)
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The server could not complete the request (error 500). Try again later.',
    )
  })

  it('rejects dotted or empty server codes so they cannot traverse the translation tree', () => {
    i18n.addResource('en', 'translation', 'errors.codes.nested.secret', 'Must not be looked up')

    const dottedCode = new ApiError(400, { code: 'nested.secret' })
    const { rerender } = render(<ErrorMessage error={dottedCode} />)
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The server could not complete the request (error 400). Try again later.',
    )

    const emptyCode = new ApiError(400, { code: '' })
    rerender(<ErrorMessage error={emptyCode} />)
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The server could not complete the request (error 400). Try again later.',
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
