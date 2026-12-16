import { screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import i18n from '../i18n'
import { fakeServer, json, renderApp, user } from '../test/app'

// The builder's module does not arrive, as after a deployment that removed it.
vi.mock('../workflows/builder/BuilderPage', () => {
  throw new Error('Failed to fetch dynamically imported module')
})

describe('RouteErrorPage', () => {
  it('says in the user\'s words that a page could not be shown, inside the application', async () => {
    fakeServer({ 'GET /api/users/me': () => json(200, user) })
    renderApp('/workflows/new')

    expect(await screen.findByRole('heading', { level: 1, name: 'This page could not be shown.' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Reload the page' })).toBeInTheDocument()
    // The header of the application stays, with the way out.
    expect(screen.getByRole('button', { name: 'Log out' })).toBeInTheDocument()
  })

  it('says it in French', async () => {
    await i18n.changeLanguage('fr')
    fakeServer({ 'GET /api/users/me': () => json(200, user) })
    renderApp('/workflows/new')
    expect(await screen.findByRole('heading', { level: 1, name: "Cette page n'a pas pu s'afficher." })).toBeInTheDocument()
  })
})
