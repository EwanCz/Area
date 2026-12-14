import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import i18n from '../i18n'
import { bodyOf, json, problem, renderApp, requestsOf } from '../test/app'
import { pageOf, serve, workflow } from './fixtures'

const list = (offset = 0) => `GET /api/workflows?limit=20&offset=${offset}`
const failedRun = { id: 'r1', status: 'failed', createdAt: '2026-12-13T13:40:00Z' }
const rowOf = async (name: string) => {
  const row = (await screen.findByRole('link', { name })).closest('tr')
  if (row === null) throw new Error(`no row for ${name}`)
  return within(row)
}
const many = (count: number, from = 0) =>
  Array.from({ length: count }, (_, i) => workflow({ id: `w${from + i}`, name: `Workflow ${from + i}` }))

afterEach(() => vi.useRealTimers())

describe('WorkflowsPage', () => {
  it('shows each workflow with its trigger, its last run and whether it is on', async () => {
    serve({ [list()]: pageOf([workflow({ enabled: true, lastRun: failedRun })]) })
    renderApp('/workflows')

    const row = await rowOf('Issue to mail')
    expect(row.getByRole('link', { name: 'Issue to mail' })).toHaveAttribute('href', '/workflows/w1')
    expect(row.getByText('GitHub · Issue opened')).toBeInTheDocument()
    expect(row.getByText('Failed')).toBeInTheDocument()
    expect(row.getByText('Dec 13, 2026, 1:40 PM')).toBeInTheDocument()
    expect(row.getByRole('switch', { name: 'Enabled: Issue to mail' })).toBeChecked()
  })

  it('says a workflow never ran, and shows a trigger the server does not list as it is', async () => {
    serve({ [list()]: pageOf([workflow({ definition: { trigger: { id: 'trigger', type: 'acme.ping' } } })]) })
    renderApp('/workflows')

    const row = await rowOf('Issue to mail')
    expect(row.getByText('No run yet')).toBeInTheDocument()
    expect(row.getByText('acme.ping')).toBeInTheDocument()
    expect(row.getByRole('switch', { name: 'Enabled: Issue to mail' })).not.toBeChecked()
  })

  it('says which service blocks a workflow, and why', async () => {
    const blockedBy = [
      { service: 'gmail', reason: 'connection.missing' },
      { service: 'github', reason: 'connection.broken' },
    ]
    serve({ [list()]: pageOf([workflow({ blockedBy })]) })
    renderApp('/workflows')

    const row = await rowOf('Issue to mail')
    expect(row.getByText('Blocked: Gmail is not connected.')).toBeInTheDocument()
    expect(row.getByText('Blocked: the connection to GitHub no longer works.')).toBeInTheDocument()
  })

  describe('pages', () => {
    it('says there is no workflow, without pages, when the user has none', async () => {
      serve({ [list()]: pageOf([]) })
      renderApp('/workflows')

      expect(await screen.findByText('You have no workflow yet.')).toBeInTheDocument()
      expect(screen.queryByRole('navigation', { name: 'Pages of workflows' })).not.toBeInTheDocument()
    })

    it('offers no next page when exactly one page of 20 exists', async () => {
      serve({ [list()]: pageOf(many(20)) })
      renderApp('/workflows')

      const pages = within(await screen.findByRole('navigation', { name: 'Pages of workflows' }))
      expect(pages.getByText('1–20 of 20')).toBeInTheDocument()
      expect(pages.getByRole('button', { name: 'Next' })).toBeDisabled()
      expect(pages.getByRole('button', { name: 'Previous' })).toBeDisabled()
    })

    it('goes to the second page when a 21st workflow exists, and back', async () => {
      const server = serve({ [list()]: pageOf(many(20), 21), [list(20)]: pageOf(many(1, 20), 21) })
      const router = renderApp('/workflows')

      await userEvent.setup().click(await screen.findByRole('link', { name: 'Next' }))

      expect(await screen.findByRole('link', { name: 'Workflow 20' })).toBeInTheDocument()
      expect(screen.getByText('21–21 of 21')).toBeInTheDocument()
      expect(router.state.location.search).toBe('?page=2')
      expect(requestsOf(server)).toContain(list(20))

      await userEvent.setup().click(screen.getByRole('link', { name: 'Previous' }))
      expect(await screen.findByText('1–20 of 21')).toBeInTheDocument()
    })

    it('says a page past the last one is empty, and leads back to the first', async () => {
      serve({ [list()]: pageOf(many(1)), [list(40)]: pageOf([], 1) })
      renderApp('/workflows?page=3')

      expect(await screen.findByText('This page is empty.')).toBeInTheDocument()
      await userEvent.setup().click(screen.getByRole('link', { name: 'Go to the first page' }))
      expect(await screen.findByRole('link', { name: 'Workflow 0' })).toBeInTheDocument()
    })

    it.each(['0', '-1', 'abc', '1.5', '1000000000'])('reads ?page=%s as the first page', async (raw) => {
      const server = serve({ [list()]: pageOf(many(1)) })
      renderApp(`/workflows?page=${raw}`)

      expect(await screen.findByRole('link', { name: 'Workflow 0' })).toBeInTheDocument()
      expect(requestsOf(server)).toContain(list(0))
    })

    // (999 999 999 - 1) × 20 = 19 999 999 960, an offset the server still reads as an integer.
    it('reads the largest page the address may name', async () => {
      const server = serve({ [list(19999999960)]: pageOf([], 1) })
      renderApp('/workflows?page=999999999')

      expect(await screen.findByText('This page is empty.')).toBeInTheDocument()
      expect(requestsOf(server)).toContain(list(19999999960))
    })
  })

  describe('the switch', () => {
    it('sends the state the user asks for, then shows the one the server answers', async () => {
      let enabled = false
      const server = serve({
        [list()]: () => pageOf([workflow({ enabled })])(),
        'PATCH /api/workflows/w1': () => {
          enabled = (bodyOf(server, server.mock.calls.length - 1) as { enabled: boolean }).enabled
          return json(200, workflow({ enabled }))
        },
      })
      renderApp('/workflows')
      const toggle = (await rowOf('Issue to mail')).getByRole('switch')

      await userEvent.setup().click(toggle)
      await waitFor(() => expect(toggle).toBeChecked())
      await userEvent.setup().click(toggle)
      await waitFor(() => expect(toggle).not.toBeChecked())

      const patches = server.mock.calls.flatMap(([, init], i) => (init?.method === 'PATCH' ? [bodyOf(server, i)] : []))
      expect(patches).toEqual([{ enabled: true }, { enabled: false }])
    })

    it('cannot be pressed again while its request is on its way', async () => {
      let answer: (response: Response) => void = () => undefined
      const server = serve({
        [list()]: pageOf([workflow()]),
        'PATCH /api/workflows/w1': () => new Promise<Response>((resolve) => (answer = resolve)),
      })
      renderApp('/workflows')
      const toggle = (await rowOf('Issue to mail')).getByRole('switch')

      const user = userEvent.setup()
      await user.click(toggle)
      expect(toggle).toHaveAttribute('aria-disabled', 'true')
      // It keeps the focus, so the state the server answers is read out on it.
      expect(toggle).toHaveFocus()
      await user.click(toggle)
      expect(requestsOf(server).filter((r) => r.startsWith('PATCH'))).toHaveLength(1)

      act(() => answer(json(200, workflow({ enabled: true }))))
      await waitFor(() => expect(toggle).toHaveAttribute('aria-disabled', 'false'))
      expect(toggle).toBeChecked()
      expect(toggle).toHaveFocus()
    })

    it('keeps the state of the server and says why when the server refuses', async () => {
      serve({ [list()]: pageOf([workflow()]), 'PATCH /api/workflows/w1': () => problem(500, 'server.internal') })
      renderApp('/workflows')
      const toggle = (await rowOf('Issue to mail')).getByRole('switch')

      await userEvent.setup().click(toggle)

      expect(await screen.findByRole('alert')).toHaveTextContent(
        '“Issue to mail” could not be enabled. The server failed. Try again later.',
      )
      expect(toggle).not.toBeChecked()
      expect(toggle).toHaveAttribute('aria-disabled', 'false')
    })
  })

  describe('polling', () => {
    it('asks again every 5 seconds and shows the new last run without a reload', async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true })
      let lastRun: object | undefined
      const server = serve({ [list()]: () => pageOf([workflow({ lastRun })])() })
      renderApp('/workflows')
      const row = await rowOf('Issue to mail')
      expect(row.getByText('No run yet')).toBeInTheDocument()
      const asked = () => requestsOf(server).filter((r) => r === list()).length
      expect(asked()).toBe(1)

      lastRun = failedRun
      await act(() => vi.advanceTimersByTimeAsync(4000))
      expect(asked()).toBe(1)
      await act(() => vi.advanceTimersByTimeAsync(1500))
      expect(asked()).toBe(2)
      expect(await row.findByText('Failed')).toBeInTheDocument()
    })

    it('does not ask while the tab is hidden', async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true })
      const server = serve({ [list()]: pageOf([workflow()]) })
      renderApp('/workflows')
      await rowOf('Issue to mail')

      vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
      await act(() => vi.advanceTimersByTimeAsync(11000))

      expect(requestsOf(server).filter((r) => r === list())).toHaveLength(1)
    })
  })

  it('reads in French', async () => {
    await i18n.changeLanguage('fr')
    serve({ [list()]: pageOf([workflow({ lastRun: failedRun })]) })
    renderApp('/workflows')

    const row = await rowOf('Issue to mail')
    expect(screen.getByRole('columnheader', { name: 'Dernière exécution' })).toBeInTheDocument()
    expect(row.getByText('Échouée')).toBeInTheDocument()
    expect(row.getByText('GitHub · Issue opened')).toHaveAttribute('lang', 'en')
    expect(row.getByText('13 déc. 2026, 13:40')).toBeInTheDocument()
    expect(row.getByRole('switch', { name: 'Activé : Issue to mail' })).toBeInTheDocument()
  })
})
