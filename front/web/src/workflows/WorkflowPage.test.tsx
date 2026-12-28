import { act, cleanup, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import i18n from '../i18n'
import { bodyOf, json, problem, renderApp, requestsOf } from '../test/app'
import { pageOf, serve, workflow } from './fixtures'

const runs = (offset = 0) => `GET /api/workflows/w1/runs?limit=20&offset=${offset}`
// A trigger, one reaction, then a condition with a branch on each side.
const withCondition = workflow({
  enabled: true,
  definition: {
    trigger: { id: 'trigger', type: 'github.issue_opened' },
    reactions: [{ id: 'node_1', type: 'gmail.send_email' }],
    condition: {
      id: 'cond',
      type: 'core.condition',
      then: [{ id: 'node_2', type: 'gmail.send_email' }],
      else: [{ id: 'node_3', type: 'gmail.send_email' }],
    },
  },
})
const run = (fields: object) => ({
  id: 'r1',
  workflowId: 'w1',
  status: 'succeeded',
  triggerData: {},
  steps: [],
  createdAt: '2026-12-13T13:40:00Z',
  ...fields,
})
const ok = (id: string, type: string, keys: object = {}) => ({ id, type, status: 'succeeded', keys })
const failedAtNode2 = run({
  status: 'failed',
  error: 'step "node_2": token expired',
  startedAt: '2026-12-13T13:40:00Z',
  finishedAt: '2026-12-13T13:40:02Z',
  steps: [
    ok('trigger', 'github.issue_opened'),
    ok('node_1', 'gmail.send_email'),
    ok('cond', 'core.condition', { result: true }),
    { id: 'node_2', type: 'gmail.send_email', status: 'failed', params: { to: 'eve@example.com' }, error: 'token expired' },
  ],
})

/** The run of `failedAtNode2` whose second node failed with `errorCode`, as the Discord node does. */
const failedWith = (errorCode: string | undefined, error = 'discord: the message is refused: Cannot send an empty message') =>
  run({
    status: 'failed',
    error: `step "node_2": ${error}`,
    startedAt: '2026-12-13T13:40:00Z',
    finishedAt: '2026-12-13T13:40:02Z',
    steps: [
      ok('trigger', 'github.issue_opened'),
      ok('node_1', 'gmail.send_email'),
      ok('cond', 'core.condition', { result: true }),
      { id: 'node_2', type: 'discord.post_message', status: 'failed', params: { text: 'Hi' }, error, errorCode },
    ],
  })

const open = async (date: string) => {
  const toggle = await screen.findByRole('button', { name: new RegExp(date) })
  await userEvent.setup().click(toggle)
  const body = document.getElementById(toggle.getAttribute('aria-controls') ?? '')
  if (body === null) throw new Error('the button controls no region')
  return within(body)
}
/** The server's English `words`, marked so, inside the translated sentence `whole`. */
const said = (scope: Pick<typeof screen, 'getByText'>, words: string, whole: string) => {
  const english = scope.getByText(words)
  expect(english).toHaveAttribute('lang', 'en')
  expect(english.parentElement?.textContent).toBe(whole)
}

const stepOf = (run: ReturnType<typeof within>, id: string) => {
  const item = run.getByText(id).closest('li')
  if (item === null) throw new Error(`no step ${id}`)
  return within(item)
}

// The edit link opens the builder, which its route loads on demand.
beforeAll(() => import('./builder/BuilderPage'))
afterEach(() => vi.useRealTimers())

describe('WorkflowPage', () => {
  it('shows the workflow, its switch and the link to edit it', async () => {
    serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([]) })
    renderApp('/workflows/w1')

    expect(await screen.findByRole('heading', { level: 1, name: 'Issue to mail' })).toBeInTheDocument()
    said(screen, 'GitHub · Issue opened', 'When: GitHub · Issue opened')
    expect(screen.getByRole('switch', { name: 'Enabled: Issue to mail' })).toBeChecked()
    expect(screen.getByText('This workflow has not run yet.')).toBeInTheDocument()

    await userEvent.setup().click(screen.getByRole('link', { name: 'Edit' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Workflow builder' })).toBeInTheDocument()
    // The builder opens on this workflow, not on an empty draft.
    expect(await screen.findByRole('textbox', { name: 'Name' })).toHaveValue('Issue to mail')
  })

  it('names the node a run failed at, and once opened, why and with what', async () => {
    serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([failedAtNode2]) })
    renderApp('/workflows/w1')

    const toggle = await screen.findByRole('button', { name: /Dec 13, 2026, 1:40 PM/ })
    expect(toggle).toHaveTextContent('Failed')
    expect(toggle).toHaveTextContent('Failed at “Gmail · Send an email” · 2 sec')
    expect(toggle).toHaveAttribute('aria-expanded', 'false')

    const body = await open('Dec 13, 2026, 1:40 PM')
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    expect(stepOf(body, 'trigger').getByText('Succeeded')).toBeInTheDocument()
    expect(stepOf(body, 'node_1').getByText('Succeeded')).toBeInTheDocument()
    expect(stepOf(body, 'cond').getByText('Succeeded · took the “then” branch')).toBeInTheDocument()
    const failed = stepOf(body, 'node_2')
    said(failed, 'token expired', 'Failed: token expired')
    expect(failed.getByText('Parameters received')).toBeInTheDocument()
    expect(failed.getByText(/"to": "eve@example.com"/)).toBeInTheDocument()
    expect(stepOf(body, 'node_3').getByText('Not executed: on the branch not taken')).toBeInTheDocument()
  })

  it('shows every node of a run that succeeded', async () => {
    const succeeded = run({
      steps: [ok('trigger', 'github.issue_opened'), ok('node_1', 'gmail.send_email'), ok('cond', 'core.condition', { result: false }), ok('node_3', 'gmail.send_email')],
    })
    serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([succeeded]) })
    renderApp('/workflows/w1')

    const body = await open('Dec 13, 2026, 1:40 PM')
    expect(stepOf(body, 'cond').getByText('Succeeded · took the “else” branch')).toBeInTheDocument()
    expect(stepOf(body, 'node_2').getByText('Not executed: on the branch not taken')).toBeInTheDocument()
    expect(stepOf(body, 'node_3').getByText('Succeeded')).toBeInTheDocument()
    expect(body.queryByText(/Failed/)).not.toBeInTheDocument()
  })

  it('says a run stopped on its way when it ended between two nodes', async () => {
    // The engine records no step for a node it never started, as when the run is cancelled.
    const cancelled = run({
      status: 'failed',
      error: 'before step "cond": context canceled',
      steps: [ok('trigger', 'github.issue_opened'), ok('node_1', 'gmail.send_email')],
    })
    serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([cancelled]) })
    renderApp('/workflows/w1')

    expect(await screen.findByRole('button', { name: /Stopped on its way/ })).not.toHaveTextContent('before its first node')
    const body = await open('Dec 13, 2026, 1:40 PM')
    said(body, 'before step "cond": context canceled', 'The run stopped on its way: before step "cond": context canceled')
    expect(body.queryByText(/executed no node/)).not.toBeInTheDocument()
    expect(stepOf(body, 'node_1').getByText('Succeeded')).toBeInTheDocument()
    expect(stepOf(body, 'cond').getByText('Not executed: the run stopped before it')).toBeInTheDocument()
  })

  it('says why a run stopped before its first node', async () => {
    const refused = run({
      status: 'failed',
      error: 'gmail is not connected',
      steps: [ok('trigger', 'github.issue_opened')],
    })
    serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([refused]) })
    renderApp('/workflows/w1')

    expect(await screen.findByRole('button', { name: /Failed before its first node/ })).toBeInTheDocument()
    const body = await open('Dec 13, 2026, 1:40 PM')
    said(body, 'gmail is not connected', 'The run executed no node: gmail is not connected')
    expect(stepOf(body, 'node_1').getByText('Not executed: the run stopped before it')).toBeInTheDocument()
  })

  it.each([
    ['queued', 'Queued', 'Not executed yet'],
    ['running', 'Running', ''],
  ])('says a %s run shows its nodes once it ends', async (status, badge, summary) => {
    serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([run({ status })]) })
    renderApp('/workflows/w1')

    const toggle = await screen.findByRole('button', { name: /Dec 13, 2026, 1:40 PM/ })
    expect(toggle).toHaveTextContent(`${badge}Dec 13, 2026, 1:40 PM${summary}`)
    const body = await open('Dec 13, 2026, 1:40 PM')
    expect(body.getByText('Its nodes show here once the run ends.')).toBeInTheDocument()
  })

  it('turns the workflow off from its page and shows the state the server answers', async () => {
    const server = serve({
      'GET /api/workflows/w1': () => json(200, withCondition),
      [runs()]: pageOf([]),
      'PATCH /api/workflows/w1': () => json(200, { ...withCondition, enabled: false }),
    })
    renderApp('/workflows/w1')
    const toggle = await screen.findByRole('switch', { name: 'Enabled: Issue to mail' })

    await userEvent.setup().click(toggle)

    await vi.waitFor(() => expect(toggle).not.toBeChecked())
    const patch = server.mock.calls.findIndex(([, init]) => init?.method === 'PATCH')
    expect(bodyOf(server, patch)).toEqual({ enabled: false })
    // The answer went into the cache: the workflow is not asked again to show it.
    expect(requestsOf(server).filter((r) => r === 'GET /api/workflows/w1')).toHaveLength(1)
  })

  it('keeps the state of the server on its page and says why when the server refuses', async () => {
    serve({
      'GET /api/workflows/w1': () => json(200, withCondition),
      [runs()]: pageOf([]),
      'PATCH /api/workflows/w1': () => problem(500, 'server.internal'),
    })
    renderApp('/workflows/w1')
    const toggle = await screen.findByRole('switch', { name: 'Enabled: Issue to mail' })

    await userEvent.setup().click(toggle)

    expect(await screen.findByRole('alert')).toHaveTextContent(
      '“Issue to mail” could not be disabled. The server failed. Try again later.',
    )
    expect(toggle).toBeChecked()
  })

  it('lists the runs newest first, as the server orders them', async () => {
    const older = run({ id: 'r0', createdAt: '2026-12-12T08:00:00Z' })
    serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([run({}), older]) })
    renderApp('/workflows/w1')

    await screen.findByRole('button', { name: /Dec 13, 2026/ })
    const toggles = screen.getAllByRole('button', { expanded: false })
    expect(toggles.map((b) => b.textContent)).toEqual([
      expect.stringContaining('Dec 13, 2026, 1:40 PM'),
      expect.stringContaining('Dec 12, 2026, 8:00 AM'),
    ])
  })

  it('shows a run that ends without a reload', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    let items = [run({ status: 'queued' })]
    const server = serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: () => pageOf(items)() })
    renderApp('/workflows/w1')
    expect(await screen.findByRole('button', { name: /Queued/ })).toBeInTheDocument()

    items = [failedAtNode2]
    await act(() => vi.advanceTimersByTimeAsync(5500))

    expect(await screen.findByRole('button', { name: /Failed at “Gmail · Send an email”/ })).toBeInTheDocument()
    expect(requestsOf(server).filter((r) => r === runs())).toHaveLength(2)
  })

  it.each([
    [404, 'workflow.not_found'],
    [400, 'request.invalid_parameter'],
  ])('says the workflow is not found when the server answers %i', async (status, code) => {
    serve({ 'GET /api/workflows/w1': () => problem(status, code), [runs()]: () => problem(status, code) })
    renderApp('/workflows/w1')

    expect(await screen.findByRole('heading', { level: 1, name: 'Workflow not found' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '← Workflows' })).toHaveAttribute('href', '/workflows')
  })

  it('reads in French', async () => {
    await i18n.changeLanguage('fr')
    serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([failedAtNode2]) })
    renderApp('/workflows/w1')

    expect(await screen.findByRole('heading', { level: 2, name: 'Exécutions' })).toBeInTheDocument()
    // The node names and the reasons of a failure come from the server, in English: marked so.
    said(screen, 'GitHub · Issue opened', 'Quand : GitHub · Issue opened')
    expect(screen.getByRole('button', { name: /Échouée à « Gmail · Send an email »/ })).toBeInTheDocument()
    const body = await open('13 déc. 2026, 13:40')
    // In the summary of the run, and on its steps.
    for (const name of screen.getAllByText('Gmail · Send an email')) {
      expect(name).toHaveAttribute('lang', 'en')
    }
    said(stepOf(body, 'node_2'), 'token expired', 'Échoué : token expired')
    expect(stepOf(body, 'node_3').getByText('Non exécuté : sur la branche non prise')).toBeInTheDocument()
  })

  // Every code of the contract is told in both languages; the server's own words follow as a detail.
  it.each([
    [
      'discord.rate_limited',
      'Failed: Discord limits how fast messages are posted in this channel and kept refusing this one. Nothing was posted.',
      'Échoué : Discord limite le rythme des messages dans ce canal et a continué à refuser celui-ci. Rien n\'a été publié.',
    ],
    [
      'discord.message_refused',
      'Failed: Discord refused the message, so nothing was posted. Check that it is not empty and has at most 2000 characters.',
      'Échoué : Discord a refusé le message, donc rien n\'a été publié. Vérifiez qu\'il n\'est pas vide et qu\'il compte 2000 caractères au plus.',
    ],
    [
      'discord.outcome_unknown',
      'Failed: Discord did not answer in time, or reported an error of its own. The message may or may not have been posted, and AREA does not post it again.',
      'Échoué : Discord n\'a pas répondu à temps, ou a signalé une erreur de son côté. Le message a pu être publié ou non, et AREA ne le publie pas une seconde fois.',
    ],
    [
      'connection.webhook_deleted',
      'Failed: The channel\'s webhook was deleted at Discord, so nothing was posted. Reconnect Discord to choose a channel again.',
      'Échoué : Le webhook du canal a été supprimé chez Discord, donc rien n\'a été publié. Reconnectez Discord pour choisir de nouveau un canal.',
    ],
    [
      'connection.webhook_refused',
      'Failed: Discord refused the channel\'s webhook, so nothing was posted. Reconnect Discord to choose a channel again.',
      'Échoué : Discord a refusé le webhook du canal, donc rien n\'a été publié. Reconnectez Discord pour choisir de nouveau un canal.',
    ],
  ])('tells why a post failed with the code %s, in English and in French', async (code, english, french) => {
    for (const [language, sentence, detail] of [
      ['en', english, 'Detail: discord: the message is refused: Cannot send an empty message'],
      ['fr', french, 'Détail : discord: the message is refused: Cannot send an empty message'],
    ]) {
      await i18n.changeLanguage(language)
      serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([failedWith(code)]) })
      renderApp('/workflows/w1')

      const body = await open(language === 'en' ? 'Dec 13, 2026, 1:40 PM' : '13 déc. 2026, 13:40')
      const failed = stepOf(body, 'node_2')
      expect(failed.getByText(sentence)).toBeInTheDocument()
      said(failed, 'discord: the message is refused: Cannot send an empty message', detail)
      cleanup()
    }
  })

  it('shows the server\'s English text of a failure whose code it does not know, or that has none', async () => {
    for (const code of ['discord.something_new', undefined]) {
      serve({ 'GET /api/workflows/w1': () => json(200, withCondition), [runs()]: pageOf([failedWith(code, 'discord answered 418')]) })
      renderApp('/workflows/w1')

      const failed = stepOf(await open('Dec 13, 2026, 1:40 PM'), 'node_2')
      said(failed, 'discord answered 418', 'Failed: discord answered 418')
      expect(failed.queryByText(/Detail/)).not.toBeInTheDocument()
      cleanup()
    }
  })
})
