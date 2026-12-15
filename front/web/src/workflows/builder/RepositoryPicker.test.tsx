import { screen, waitFor, within } from '@testing-library/react'
import userEvent, { type UserEvent } from '@testing-library/user-event'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'
import i18n from '../../i18n'
import { json, problem, renderApp, requestsOf } from '../../test/app'
import { builder, connectedTo, mvpAbout } from './fixtures'
import { choose, press, tabTo } from './keyboard'

beforeAll(() => import('./BuilderPage'))
afterEach(() => sessionStorage.clear())

const listing = (offset: number) => `GET /api/connections/github/repositories?limit=100&offset=${offset}`

/** The repository `n` of the user's account, as the server lists it. */
const repository = (n: number) => ({ fullName: `octo-org/repo-${n}`, repositoryId: 1000 + n, installationId: 7 })

/** A page of the listing: the repositories from `from` to `to` (excluded) of `total`. */
const page = (from: number, to: number, total: number) => () =>
  json(200, { items: Array.from({ length: to - from }, (_, i) => repository(from + i)), total })

/** Opens the builder on a new workflow whose trigger is a pull request opened. */
async function startWithTrigger(user: UserEvent) {
  renderApp('/workflows/new')
  await press(user, 'Choose a trigger')
  await choose(user, 'A pull request is opened')
  await waitFor(() => expect(screen.getByRole('heading', { level: 2, name: 'A pull request is opened' })).toHaveFocus())
}

const repositoryField = () => screen.getByRole('textbox', { name: 'repository (required)' })

describe('the repositories offered for the repository of a GitHub node', () => {
  it('fills the field with the repository chosen with the keyboard, and puts the focus in the field', async () => {
    const user = userEvent.setup()
    const server = builder({ [listing(0)]: page(0, 3, 3) })
    await startWithTrigger(user)
    // Nothing is asked of the server until the user asks for the list.
    expect(requestsOf(server).filter((r) => r.includes('repositories'))).toEqual([])

    await press(user, 'Pick a repository')
    expect(await screen.findByText('Your repositories (3 of 3)')).toBeInTheDocument()
    await choose(user, 'octo-org/repo-1')

    await waitFor(() => expect(repositoryField()).toHaveFocus())
    expect(repositoryField()).toHaveValue('octo-org/repo-1')
    expect(requestsOf(server).filter((r) => r.includes('repositories'))).toEqual([listing(0)])
  })

  it('fills the field with the repository chosen with the mouse', async () => {
    const user = userEvent.setup()
    builder({ [listing(0)]: page(0, 3, 3) })
    await startWithTrigger(user)

    await user.click(screen.getByRole('button', { name: 'Pick a repository' }))
    await user.click(await screen.findByRole('menuitem', { name: 'octo-org/repo-2' }))

    await waitFor(() => expect(repositoryField()).toHaveFocus())
    expect(repositoryField()).toHaveValue('octo-org/repo-2')
  })

  it('replaces what was typed, and keeps typing possible afterwards', async () => {
    const user = userEvent.setup()
    builder({ [listing(0)]: page(0, 1, 1) })
    await startWithTrigger(user)
    await user.type(repositoryField(), 'EwanCz/Ar')

    await user.click(screen.getByRole('button', { name: 'Pick a repository' }))
    await user.click(await screen.findByRole('menuitem', { name: 'octo-org/repo-0' }))
    await waitFor(() => expect(repositoryField()).toHaveValue('octo-org/repo-0'))
    await user.type(repositoryField(), '2')
    expect(repositoryField()).toHaveValue('octo-org/repo-02')
  })

  it('closes with Escape on its button, and the field keeps what it held', async () => {
    const user = userEvent.setup()
    builder({ [listing(0)]: page(0, 1, 1) })
    await startWithTrigger(user)
    await user.type(repositoryField(), 'EwanCz/Area')
    await press(user, 'Pick a repository')
    await screen.findByRole('menu')
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByRole('button', { name: 'Pick a repository' })).toHaveFocus())
    expect(repositoryField()).toHaveValue('EwanCz/Area')
  })

  it('lets the user type owner/name while the list is loading', async () => {
    const user = userEvent.setup()
    builder({ [listing(0)]: () => new Promise<Response>(() => {}) })
    await startWithTrigger(user)

    await user.click(screen.getByRole('button', { name: 'Pick a repository' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Loading your repositories…')
    await user.keyboard('{Escape}')
    await tabTo(user, repositoryField())
    await user.keyboard('EwanCz/Area')
    expect(repositoryField()).toHaveValue('EwanCz/Area')
  })

  it('says the list could not be loaded, lets the user type, and asks again when the list is opened again', async () => {
    const user = userEvent.setup()
    let answer: () => Response = () => problem(502, 'service.unavailable')
    builder({ [listing(0)]: () => answer() })
    await startWithTrigger(user)

    await press(user, 'Pick a repository')
    expect(await screen.findByRole('status')).toHaveTextContent('Your repositories could not be loaded. Type owner/name instead, or try again.')
    await user.keyboard('{Escape}')
    await tabTo(user, repositoryField())
    await user.keyboard('EwanCz/Area')
    expect(repositoryField()).toHaveValue('EwanCz/Area')

    answer = page(0, 2, 2)
    await press(user, 'Pick a repository')
    expect(await screen.findByRole('menuitem', { name: 'octo-org/repo-1' })).toBeInTheDocument()
    expect(screen.queryByText(/could not be loaded/)).not.toBeInTheDocument()
  })

  it('asks again from the menu with its Try again item', async () => {
    const user = userEvent.setup()
    let answer: () => Response = () => problem(502, 'service.unavailable')
    const server = builder({ [listing(0)]: () => answer() })
    await startWithTrigger(user)

    await press(user, 'Pick a repository')
    await screen.findByText(/could not be loaded/)
    answer = page(0, 2, 2)
    await choose(user, 'Try again')
    expect(await screen.findByRole('menuitem', { name: 'octo-org/repo-1' })).toBeInTheDocument()
    expect(screen.queryByText(/could not be loaded/)).not.toBeInTheDocument()
    expect(requestsOf(server).filter((r) => r.includes('repositories'))).toEqual([listing(0), listing(0)])
  })

  it('shows a connection GitHub refused as not working, with the way to connect it again', async () => {
    const user = userEvent.setup()
    let connections = connectedTo('github', 'gmail')
    builder({
      'GET /api/connections': () => connections(),
      [listing(0)]: () => {
        // The server marked the connection broken before it answered.
        connections = () =>
          json(200, {
            items: [
              { service: 'github', status: 'broken', reason: 'connection.token_refused', connectedAt: '2026-12-14T10:00:00Z' },
              { service: 'gmail', status: 'connected', connectedAt: '2026-12-14T10:00:00Z' },
            ],
          })
        return problem(409, 'connection.required')
      },
    })
    await startWithTrigger(user)

    await user.click(screen.getByRole('button', { name: 'Pick a repository' }))
    // The panel says GitHub does not work, and offers to connect it again.
    expect(await screen.findByRole('button', { name: 'Reconnect GitHub' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Pick a repository' })).not.toBeInTheDocument()
    // The focus is not lost with the button: the keyboard user is back in the field.
    await waitFor(() => expect(repositoryField()).toHaveFocus())
    await user.keyboard('EwanCz/Area')
    expect(repositoryField()).toHaveValue('EwanCz/Area')
  })

  it('says to install the GitHub App when the account reaches no repository', async () => {
    const user = userEvent.setup()
    builder({ [listing(0)]: page(0, 0, 0) })
    await startWithTrigger(user)

    await press(user, 'Pick a repository')
    const hint = await screen.findByRole('status')
    expect(hint).toHaveTextContent('Install the GitHub App of this server on the repositories you want to use')
    expect(hint).toHaveTextContent('You can type owner/name meanwhile.')
    expect(screen.queryByText(/Your repositories \(/)).not.toBeInTheDocument()
  })

  // The server answers at most 100 repositories a page.
  describe('pages', () => {
    it('shows no way to ask for more when the account holds exactly one page', async () => {
      const user = userEvent.setup()
      builder({ [listing(0)]: page(0, 100, 100) })
      await startWithTrigger(user)
      await press(user, 'Pick a repository')
      expect(await screen.findByText('Your repositories (100 of 100)')).toBeInTheDocument()
      expect(screen.getAllByRole('menuitem')).toHaveLength(100)
      expect(screen.queryByRole('menuitem', { name: 'Show more' })).not.toBeInTheDocument()
    })

    it('reads the next page when the account holds one more than a page, with the keyboard', async () => {
      const user = userEvent.setup()
      const server = builder({ [listing(0)]: page(0, 100, 101), [listing(100)]: page(100, 101, 101) })
      await startWithTrigger(user)
      await press(user, 'Pick a repository')
      expect(await screen.findByText('Your repositories (100 of 101)')).toBeInTheDocument()

      await user.keyboard('{End}')
      expect(screen.getByRole('menuitem', { name: 'Show more' })).toHaveFocus()
      await user.keyboard('{Enter}')

      expect(await screen.findByText('Your repositories (101 of 101)')).toBeInTheDocument()
      expect(screen.getByRole('menu')).toBeInTheDocument() // the menu stays open
      expect(screen.getByRole('menuitem', { name: 'octo-org/repo-100' })).toBeInTheDocument()
      expect(screen.queryByRole('menuitem', { name: 'Show more' })).not.toBeInTheDocument()
      expect(requestsOf(server).filter((r) => r.includes('repositories'))).toEqual([listing(0), listing(100)])
    })

    it('reads page after page with the mouse until the account is read, and never asks past it', async () => {
      const user = userEvent.setup()
      const server = builder({ [listing(0)]: page(0, 100, 250), [listing(100)]: page(100, 200, 250), [listing(200)]: page(200, 250, 250) })
      await startWithTrigger(user)
      await user.click(screen.getByRole('button', { name: 'Pick a repository' }))
      await screen.findByText('Your repositories (100 of 250)')

      await user.click(screen.getByRole('menuitem', { name: 'Show more' }))
      await screen.findByText('Your repositories (200 of 250)')
      await user.click(screen.getByRole('menuitem', { name: 'Show more' }))
      await screen.findByText('Your repositories (250 of 250)')

      expect(screen.queryByRole('menuitem', { name: 'Show more' })).not.toBeInTheDocument()
      // Chosen from the last page, the repository goes in the field.
      await user.click(screen.getByRole('menuitem', { name: 'octo-org/repo-249' }))
      await waitFor(() => expect(repositoryField()).toHaveValue('octo-org/repo-249'))
      expect(requestsOf(server).filter((r) => r.includes('repositories'))).toEqual([listing(0), listing(100), listing(200)])
    })

    it('keeps what was read and offers to try again when the next page fails', async () => {
      const user = userEvent.setup()
      let second: () => Response = () => problem(502, 'service.unavailable')
      builder({ [listing(0)]: page(0, 100, 101), [listing(100)]: () => second() })
      await startWithTrigger(user)
      await user.click(screen.getByRole('button', { name: 'Pick a repository' }))
      await screen.findByText('Your repositories (100 of 101)')

      await user.click(screen.getByRole('menuitem', { name: 'Show more' }))
      expect(await screen.findByText(/could not be loaded/)).toBeInTheDocument()
      expect(screen.getByRole('menuitem', { name: 'octo-org/repo-99' })).toBeInTheDocument()

      second = page(100, 101, 101)
      await user.click(screen.getByRole('menuitem', { name: 'Try again' }))
      expect(await screen.findByRole('menuitem', { name: 'octo-org/repo-100' })).toBeInTheDocument()
    })
  })

  describe('where it is offered', () => {
    it('is offered for the repository of the reaction that comments on a pull request too', async () => {
      const user = userEvent.setup()
      builder({ [listing(0)]: page(0, 2, 2) })
      await startWithTrigger(user)
      await press(user, 'Add a step')
      await choose(user, 'Comment on a pull request')

      await press(user, 'Pick a repository')
      await choose(user, 'octo-org/repo-1')
      await waitFor(() => expect(screen.getByRole('textbox', { name: 'repository (required)' })).toHaveValue('octo-org/repo-1'))
      // Another parameter of the same step takes none.
      expect(screen.getAllByRole('button', { name: 'Pick a repository' })).toHaveLength(1)
    })

    it('is not offered for a parameter whose declaration holds no picker', async () => {
      const user = userEvent.setup()
      builder()
      await startWithTrigger(user)
      await press(user, 'Add a step')
      await choose(user, 'Send an email')
      expect(await screen.findByRole('textbox', { name: 'to (required)' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: 'Pick a repository' })).not.toBeInTheDocument()
    })

    // The client reads the declaration, not the name of the parameter or of the service.
    it('is offered for any parameter the server declares a picker for, and for no other', async () => {
      const user = userEvent.setup()
      const about = await mvpAbout().json()
      const declare = (nodeType: string, name: string, picker?: string) => {
        const node = about.services.flatMap((s: { nodes: { type: string; params: object[] }[] }) => s.nodes).find((n: { type: string }) => n.type === nodeType)
        const param = node.params.find((p: { name: string }) => p.name === name)
        param.picker = picker
      }
      declare('github.pull_request_opened', 'repository', undefined) // named repository, declared none
      declare('github.comment_pull_request', 'repository', undefined)
      declare('github.comment_pull_request', 'text', 'github.repositories') // named otherwise, declared one
      builder({ 'GET /api/about.json': () => json(200, about), [listing(0)]: page(0, 1, 1) })
      await startWithTrigger(user)
      expect(screen.queryByRole('button', { name: 'Pick a repository' })).not.toBeInTheDocument()

      await press(user, 'Add a step')
      await choose(user, 'Comment on a pull request')
      expect(screen.getAllByRole('button', { name: 'Pick a repository' })).toHaveLength(1)
      await press(user, 'Pick a repository')
      await choose(user, 'octo-org/repo-0')
      await waitFor(() => expect(screen.getByRole('textbox', { name: 'text (required)' })).toHaveValue('octo-org/repo-0'))
    })

    it.each(['gitlab.projects', 'constructor', 'github.repositories ', ''])(
      'offers nothing for the picker %j this client does not know, and the field stays a text field',
      async (unknown) => {
        const user = userEvent.setup()
        const about = await mvpAbout().json()
        about.services[0].nodes[0].params[0].picker = unknown
        builder({ 'GET /api/about.json': () => json(200, about) })
        await startWithTrigger(user)
        expect(screen.queryByRole('button', { name: 'Pick a repository' })).not.toBeInTheDocument()
        await tabTo(user, repositoryField())
        await user.keyboard('EwanCz/Area')
        expect(repositoryField()).toHaveValue('EwanCz/Area')
      },
    )

    it.each([
      ['not connected', connectedTo('gmail')],
      [
        'broken',
        () => json(200, { items: [{ service: 'github', status: 'broken', reason: 'connection.expired', connectedAt: '2026-12-14T10:00:00Z' }] }),
      ],
    ])('is not offered while GitHub is %s, where the panel says how to connect it', async (_, connections) => {
      const user = userEvent.setup()
      builder({ 'GET /api/connections': connections })
      await startWithTrigger(user)
      expect(screen.getByText(/^GitHub is not connected\./)).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: 'Pick a repository' })).not.toBeInTheDocument()
      expect(repositoryField()).toBeEnabled()
    })
  })

  it('is in French end to end', async () => {
    await i18n.changeLanguage('fr')
    const user = userEvent.setup()
    builder({ [listing(0)]: page(0, 100, 101) })
    renderApp('/workflows/new')
    await press(user, 'Choisir un déclencheur')
    await choose(user, 'A pull request is opened')
    await press(user, 'Choisir un dépôt')
    expect(await screen.findByText('Vos dépôts (100 sur 101)')).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: 'Afficher la suite' })).toBeInTheDocument()
    expect(within(screen.getByRole('menu')).queryByText(/Show more|Your repositories/)).not.toBeInTheDocument()
  })
})
