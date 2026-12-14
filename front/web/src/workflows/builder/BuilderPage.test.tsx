import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent, { type UserEvent } from '@testing-library/user-event'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '../../i18n'
import { leaveFor } from '../../services/leaveFor'
import { bodyOf, json, problem, renderApp, requestsOf } from '../../test/app'
import { pageOf, serve, workflow } from '../fixtures'
import { connectedTo, mvpAbout, mvpDefinition } from './fixtures'

vi.mock('../../services/leaveFor', () => ({ leaveFor: vi.fn() }))

// The route loads the builder on demand: loaded once here, the first test does
// not spend its waiting time on compiling it.
beforeAll(() => import('./BuilderPage'))
beforeEach(() => vi.mocked(leaveFor).mockClear())
afterEach(() => sessionStorage.clear())

type Handlers = Parameters<typeof serve>[0]
const builder = (handlers: Handlers = {}) =>
  serve({ 'GET /api/about.json': mvpAbout, 'GET /api/connections': connectedTo('github', 'gmail'), ...handlers })

/** Presses Tab until `element` has the focus: it fails when the keyboard cannot reach it. */
async function tabTo(user: UserEvent, element: HTMLElement) {
  for (let i = 0; i < 100; i++) {
    if (document.activeElement === element) {
      return
    }
    await user.tab()
  }
  throw new Error(`Tab never reaches ${element.outerHTML.slice(0, 120)}`)
}

/** Reaches a button with Tab and presses Enter on it. */
async function press(user: UserEvent, name: string, index = 0) {
  const button = (await screen.findAllByRole('button', { name }))[index]
  if (button === undefined) throw new Error(`no button ${name}`)
  await tabTo(user, button)
  await user.keyboard('{Enter}')
}

/** Moves down an open menu with the arrow keys to `name`, and chooses it with Enter. */
async function choose(user: UserEvent, name: string) {
  const item = await screen.findByRole('menuitem', { name })
  for (let i = 0; i < 30; i++) {
    if (document.activeElement === item) {
      await user.keyboard('{Enter}')
      return
    }
    await user.keyboard('{ArrowDown}')
  }
  throw new Error(`the arrow keys never reach ${name}`)
}

/** Reaches a field with Tab and types `text` in it. */
async function type(user: UserEvent, name: string, text: string) {
  await tabTo(user, await screen.findByRole('textbox', { name }))
  await user.keyboard(text)
}

/** Inserts the key `key` of an earlier step in the field `param`, from its menu. */
async function insert(user: UserEvent, param: string, key: string) {
  await press(user, `Insert a value in ${param}`)
  await choose(user, key)
}

/** Builds the MVP workflow with the keyboard only, as a user who cannot use a mouse. */
async function buildMvp(user: UserEvent) {
  await press(user, 'Choose a trigger')
  await choose(user, 'A pull request is opened')
  await waitFor(() => expect(screen.getByRole('heading', { level: 2, name: 'A pull request is opened' })).toHaveFocus())
  await type(user, 'repository (required)', 'EwanCz/Area')

  await press(user, 'Add a step')
  await choose(user, 'Condition')
  await waitFor(() => expect(screen.getByRole('heading', { level: 2, name: 'Condition' })).toHaveFocus())
  await insert(user, 'left', 'base_branch')
  await user.selectOptions(screen.getByRole('combobox', { name: 'operator (required)' }), 'equals')
  await type(user, 'right (optional)', 'main')

  await press(user, 'Add a reaction if true')
  await choose(user, 'Send an email')
  await type(user, 'to (required)', 'me@example.com')
  await insert(user, 'subject', 'title')

  await press(user, 'Add a reaction if true')
  await choose(user, 'Comment on a pull request')
  await insert(user, 'repository', 'repository')
  await insert(user, 'number', 'number')
  await type(user, 'text (required)', 'Thanks @')
  await insert(user, 'text', 'author')

  await type(user, 'Name', 'PR to main')
}

describe('BuilderPage', () => {
  it('builds the MVP workflow with the keyboard only and saves it', async () => {
    const user = userEvent.setup()
    const saved = workflow({ id: 'w9', name: 'PR to main', definition: mvpDefinition })
    const server = builder({
      'POST /api/workflows': () => json(201, saved),
      'GET /api/workflows/w9': () => json(200, saved),
      'GET /api/workflows/w9/runs?limit=20&offset=0': pageOf([]),
    })
    renderApp('/workflows/new')

    await buildMvp(user)
    await press(user, 'Save')

    // The detail page of the new workflow opens.
    expect(await screen.findByRole('heading', { level: 1, name: 'PR to main' })).toBeInTheDocument()
    const requests = requestsOf(server)
    expect(requests.filter((r) => r === 'POST /api/workflows')).toHaveLength(1)
    expect(bodyOf(server, requests.indexOf('POST /api/workflows'))).toEqual({ name: 'PR to main', definition: mvpDefinition })
    // Several hundred Tab presses: about 2 s alone, more on a loaded machine.
  }, 15_000)

  it('works with the mouse: every button of the canvas takes a click', async () => {
    const user = userEvent.setup()
    builder()
    renderApp('/workflows/new')

    await user.click(await screen.findByRole('button', { name: 'Choose a trigger' }))
    await user.click(await screen.findByRole('menuitem', { name: 'A pull request is opened' }))
    await user.click(screen.getByRole('button', { name: 'Add a step' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Send an email' }))
    await user.click(screen.getByRole('button', { name: 'Add a step here' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Comment on a pull request' }))

    await user.click(screen.getByRole('button', { name: 'A pull request is opened' }))
    expect(screen.getByRole('heading', { level: 2, name: 'A pull request is opened' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Remove Send an email' }))
    expect(screen.queryByRole('button', { name: 'Send an email' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Comment on a pull request' })).toBeInTheDocument()
  })

  it('refuses a second condition with the reason, wherever the menu offers one', async () => {
    const user = userEvent.setup()
    builder()
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Add a step')
    await choose(user, 'Send an email')

    // Before the last reaction, the condition cannot go.
    await press(user, 'Add a step here')
    const early = await screen.findByRole('menuitem', { name: /^Condition/ })
    expect(early).toHaveAttribute('aria-disabled', 'true')
    expect(early).toHaveTextContent('The condition comes after the last reaction.')
    await user.keyboard('{Escape}')

    await press(user, 'Add a step')
    await choose(user, 'Condition')
    const steps = screen.getAllByRole('button', { name: /^Remove / }).length

    // In a branch, and on the chain, a second one is refused, and choosing it adds nothing.
    for (const [name, index] of [['Add a reaction if true', 0], ['Add a reaction otherwise', 0], ['Add a step here', 1]] as const) {
      await press(user, name, index)
      const second = await screen.findByRole('menuitem', { name: /^Condition/ })
      expect(second).toHaveAttribute('aria-disabled', 'true')
      expect(second).toHaveTextContent('A workflow holds one condition at most.')
      await choose(user, second.textContent ?? '')
      expect(screen.getByRole('menu')).toBeInTheDocument()
      await user.keyboard('{Escape}')
      expect(screen.getAllByRole('button', { name: /^Remove / })).toHaveLength(steps)
    }
  })

  it('names the branch of each reaction, and of each button that adds one', async () => {
    const user = userEvent.setup()
    builder()
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Add a step')
    await choose(user, 'Condition')
    await press(user, 'Add a reaction if true')
    await choose(user, 'Send an email')
    await press(user, 'Add a reaction otherwise')
    await choose(user, 'Comment on a pull request')

    // A screen reader goes through the buttons one by one: each says its branch.
    expect(screen.getByText('Gmail · Reaction if true')).toBeInTheDocument()
    expect(screen.getByText('GitHub · Reaction otherwise')).toBeInTheDocument()
    for (const name of ['Add a reaction if true', 'Add a reaction otherwise', 'Add a step here, if true', 'Add a step here, otherwise']) {
      expect(screen.getAllByRole('button', { name })).toHaveLength(1)
    }
  })

  it('puts the focus back in the field after inserting a value, and on its button after Escape', async () => {
    const user = userEvent.setup()
    builder()
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Add a step')
    await choose(user, 'Send an email')

    // The value goes where the cursor is, here before what was typed, and the cursor after it.
    await type(user, 'subject (required)', 'PR{Home}')
    await insert(user, 'subject', 'title')
    const subject = screen.getByRole('textbox', { name: 'subject (required)' })
    await waitFor(() => expect(subject).toHaveFocus())
    await user.keyboard(': ')
    expect(subject).toHaveValue('{{ trigger.title }}: PR')

    await press(user, 'Insert a value in subject')
    await screen.findByRole('menu')
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByRole('button', { name: 'Insert a value in subject' })).toHaveFocus())
    expect(subject).toHaveValue('{{ trigger.title }}: PR')

    // A step removed takes the focused button with it: the focus goes to the canvas, not the page.
    await press(user, 'Remove this step')
    expect(screen.queryByRole('button', { name: 'Send an email' })).not.toBeInTheDocument()
    expect(screen.getByRole('region', { name: 'Steps of the workflow' })).toHaveFocus()
  })

  it('says why it cannot save a draft without trigger, and sends nothing', async () => {
    const user = userEvent.setup()
    const server = builder()
    renderApp('/workflows/new')

    const save = await screen.findByRole('button', { name: 'Save' })
    expect(save).toHaveAttribute('aria-disabled', 'true')
    expect(save).toHaveAccessibleDescription('Choose a trigger first.')
    await press(user, 'Save')
    expect(requestsOf(server).filter((r) => r.startsWith('POST'))).toEqual([])
  })

  it('sends one save however often Save is pressed while it is on its way', async () => {
    const user = userEvent.setup()
    const server = builder({ 'POST /api/workflows': () => new Promise<Response>(() => {}) })
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Save')
    const saving = await screen.findByRole('button', { name: 'Saving…' })
    expect(saving).toHaveAttribute('aria-disabled', 'true')
    await user.click(saving)
    await user.keyboard('{Enter}')
    expect(requestsOf(server).filter((r) => r === 'POST /api/workflows')).toHaveLength(1)
  })

  it('shows what the server refuses on the step, the parameter and the name it names, and the rest above', async () => {
    const user = userEvent.setup()
    const server = builder({
      'POST /api/workflows': () =>
        problem(422, 'workflow.invalid', {
          errors: [
            { step: 'node_1', field: 'to', detail: 'is required' },
            { field: 'name', detail: 'a name is 1 to 100 characters' },
            { detail: 'a workflow needs a reaction it can run' },
          ],
        }),
    })
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Add a step')
    await choose(user, 'Send an email')
    await press(user, 'Save')

    expect(await screen.findByText('a workflow needs a reaction it can run')).toBeInTheDocument()
    expect(screen.getByText('The server refuses the workflow.')).toBeInTheDocument()
    expect(screen.getByRole('textbox', { name: 'Name' })).toHaveAccessibleDescription(
      'The server refuses this name: a name is 1 to 100 characters',
    )
    // The step carries the count; its panel, the parameter's refusal.
    expect(screen.getByText('1 error')).toBeInTheDocument()
    const to = screen.getByRole('textbox', { name: 'to (required)' })
    expect(to).toHaveAttribute('aria-invalid', 'true')
    expect(to).toHaveAccessibleDescription('The server refuses this parameter: is required')
    // The server's words are English, and the screen says so.
    expect(screen.getByText('is required')).toHaveAttribute('lang', 'en')

    // Once the user changes it, the refusal no longer holds.
    await type(user, 'to (required)', 'me@example.com')
    expect(to).toHaveAttribute('aria-invalid', 'false')
    expect(screen.queryByText('1 error')).not.toBeInTheDocument()
    expect(requestsOf(server).filter((r) => r === 'POST /api/workflows')).toHaveLength(1)
  })

  it('forgets what the server refused in the steps removed with their condition', async () => {
    const user = userEvent.setup()
    builder({
      'POST /api/workflows': () =>
        problem(422, 'workflow.invalid', { errors: [{ step: 'node_2', field: 'to', detail: 'is required' }] }),
    })
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Add a step')
    await choose(user, 'Condition')
    await press(user, 'Add a reaction if true')
    await choose(user, 'Send an email')
    await press(user, 'Save')
    expect(await screen.findByText('1 error')).toBeInTheDocument()

    await press(user, 'Remove Condition')
    expect(screen.queryByRole('button', { name: 'Send an email' })).not.toBeInTheDocument()
    expect(screen.queryByText('is required')).not.toBeInTheDocument()
    expect(screen.queryByText('The server refuses the workflow.')).not.toBeInTheDocument()
  })

  it('announces a refusal that only names parameters, where a screen reader hears it', async () => {
    const user = userEvent.setup()
    builder({
      'POST /api/workflows': () =>
        problem(422, 'workflow.invalid', { errors: [{ step: 'node_1', field: 'to', detail: 'is required' }] }),
    })
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Add a step')
    await choose(user, 'Send an email')
    // The region is there before the answer: a region that appears with its text is not always read.
    const news = screen.getByRole('status')
    expect(news).toBeEmptyDOMElement()
    await press(user, 'Save')

    await waitFor(() =>
      expect(news).toHaveTextContent('The server refuses the workflow: 1 error is marked where it applies.'),
    )
    await type(user, 'to (required)', 'me@example.com')
    expect(news).toBeEmptyDOMElement()
  })

  it('opens a workflow, and saves it in place', async () => {
    const user = userEvent.setup()
    const stored = workflow({ id: 'w1', name: 'PR to main', definition: mvpDefinition })
    let reads = 0
    const server = builder({
      // The page of the workflow asks again once saved; that answer never comes,
      // so what it shows is what the save answered.
      'GET /api/workflows/w1': () => (reads++ === 0 ? json(200, stored) : new Promise<Response>(() => {})),
      'PUT /api/workflows/w1': () => json(200, { ...stored, name: 'PR to main, mailed' }),
      'GET /api/workflows/w1/runs?limit=20&offset=0': pageOf([]),
    })
    renderApp('/workflows/w1/edit')

    expect(await screen.findByRole('textbox', { name: 'Name' })).toHaveValue('PR to main')
    for (const name of ['A pull request is opened', 'Condition', 'Send an email', 'Comment on a pull request']) {
      expect(screen.getByRole('button', { name })).toBeInTheDocument()
    }
    await press(user, 'Send an email')
    expect(screen.getByRole('heading', { level: 2, name: 'Send an email' })).toHaveFocus()
    expect(screen.getByRole('textbox', { name: 'subject (required)' })).toHaveValue('{{ trigger.title }}')

    // Tab selects the whole name, as a browser does: typing replaces it.
    await type(user, 'Name', 'PR to main, mailed')
    await press(user, 'Save')
    expect(await screen.findByRole('heading', { level: 1, name: 'PR to main, mailed' })).toBeInTheDocument()
    expect(bodyOf(server, requestsOf(server).indexOf('PUT /api/workflows/w1'))).toEqual({
      name: 'PR to main, mailed',
      definition: mvpDefinition,
    })
  })

  it('shows a stored value the options of its parameter do not list, rather than an empty choice', async () => {
    const user = userEvent.setup()
    const condition = { ...mvpDefinition.condition, params: { ...mvpDefinition.condition.params, operator: 'equal' } }
    const stored = workflow({ id: 'w1', definition: { ...mvpDefinition, condition } })
    builder({ 'GET /api/workflows/w1': () => json(200, stored) })
    renderApp('/workflows/w1/edit')
    await press(user, 'Condition')
    const operator = screen.getByRole('combobox', { name: 'operator (required)' })
    expect(operator).toHaveValue('equal')
    expect(within(operator).getByRole('option', { name: 'equal' })).toBeInTheDocument()
  })

  it('says what a save refused for another reason, in the user\'s words', async () => {
    const user = userEvent.setup()
    const stored = workflow({ id: 'w1', name: 'PR to main', enabled: true, definition: mvpDefinition })
    builder({
      'GET /api/workflows/w1': () => json(200, stored),
      'PUT /api/workflows/w1': () => problem(422, 'workflow.source_unreachable'),
    })
    renderApp('/workflows/w1/edit')
    await press(user, 'Save')
    expect(await screen.findByRole('alert')).toHaveTextContent(i18n.t('errors.codes.workflow.source_unreachable'))
  })

  it('keeps the draft while the user connects a service, and comes back to it', async () => {
    const user = userEvent.setup()
    const server = builder({
      'GET /api/connections': connectedTo('github'),
      'POST /api/connections': () => json(202, { authorizationUrl: 'https://provider.example/consent' }),
    })
    const router = renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await type(user, 'repository (required)', 'EwanCz/Area')
    await press(user, 'Add a step')
    await choose(user, 'Send an email')
    await type(user, 'to (required)', 'me@example.com')

    expect(screen.getByText(/^Gmail is not connected\./)).toBeInTheDocument()
    await press(user, 'Connect Gmail')
    expect(leaveFor).toHaveBeenCalledWith('https://provider.example/consent')
    expect(screen.getByRole('button', { name: 'Connect Gmail' })).toHaveAttribute('aria-disabled', 'true')
    // Back from the provider with the browser's back button, the page shows as it was left.
    act(() => {
      window.dispatchEvent(new Event('pageshow'))
    })
    expect(screen.getByRole('button', { name: 'Connect Gmail' })).toHaveAttribute('aria-disabled', 'false')
    expect(bodyOf(server, requestsOf(server).indexOf('POST /api/connections'))).toEqual({ service: 'gmail' })

    // The provider sends the browser back to the services page, which sends it on to the builder.
    server.mockRestore()
    builder({ 'GET /api/connections': connectedTo('github', 'gmail') })
    router.dispose()
    document.body.innerHTML = ''
    const back = renderApp('/services?service=gmail')

    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Gmail is connected.'))
    expect(back.state.location.pathname).toBe('/workflows/new')
    expect(screen.getByRole('button', { name: 'Send an email' })).toBeInTheDocument()
    await press(user, 'Send an email')
    expect(screen.getByRole('textbox', { name: 'to (required)' })).toHaveValue('me@example.com')
    await press(user, 'A pull request is opened')
    expect(screen.getByRole('textbox', { name: 'repository (required)' })).toHaveValue('EwanCz/Area')
    // Taken back once: another return from a provider stays on the services page.
    expect(sessionStorage.length).toBe(0)
  })

  it('never keeps the value of a secret parameter in the tab while the user connects a service', async () => {
    const user = userEvent.setup()
    const about = await mvpAbout().json()
    const gmail = about.services.find((s: { id: string }) => s.id === 'gmail')
    gmail.nodes[0].params.push({ name: 'token', type: 'string', required: false, secret: true, description: 'A token.' })
    builder({
      'GET /api/about.json': () => json(200, about),
      'GET /api/connections': connectedTo('github'),
      'POST /api/connections': () => json(202, { authorizationUrl: 'https://provider.example/consent' }),
    })
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Add a step')
    await choose(user, 'Send an email')
    await type(user, 'to (required)', 'me@example.com')
    const note = screen.getByText(/^Your draft is kept while you connect\./)
    expect(note).not.toHaveTextContent('Secret values')
    await tabTo(user, screen.getByLabelText('token (optional)'))
    await user.keyboard('s3cret')
    expect(note).toHaveTextContent('Your draft is kept while you connect. Secret values are not kept: type them again when you come back.')

    await press(user, 'Connect Gmail')
    expect(leaveFor).toHaveBeenCalled()
    const kept = sessionStorage.getItem('area.builder.draft') ?? ''
    expect(kept).not.toContain('s3cret')
    expect(JSON.parse(kept).draft.reactions[0].params).toEqual({ to: 'me@example.com' })
  })

  it('forgets the draft when the connection cannot start, so no later return comes back to it', async () => {
    const user = userEvent.setup()
    builder({
      'GET /api/connections': connectedTo('github'),
      'POST /api/connections': () => problem(422, 'connection.service_unknown'),
    })
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Add a step')
    await choose(user, 'Send an email')
    await press(user, 'Connect Gmail')

    expect(await screen.findByText('This service cannot be connected on this server.')).toBeInTheDocument()
    expect(leaveFor).not.toHaveBeenCalled()
    expect(sessionStorage.getItem('area.builder.draft')).toBeNull()
  })

  it('leaves why one service could not connect on its own steps', async () => {
    const user = userEvent.setup()
    builder({
      'GET /api/connections': connectedTo(),
      'POST /api/connections': () => problem(422, 'connection.service_unknown'),
    })
    renderApp('/workflows/new')
    await press(user, 'Choose a trigger')
    await choose(user, 'A pull request is opened')
    await press(user, 'Add a step')
    await choose(user, 'Send an email')
    await press(user, 'Connect Gmail')
    expect(await screen.findByText('This service cannot be connected on this server.')).toBeInTheDocument()

    await press(user, 'A pull request is opened')
    expect(screen.getByRole('button', { name: 'Connect GitHub' })).toBeInTheDocument()
    expect(screen.queryByText('This service cannot be connected on this server.')).not.toBeInTheDocument()
  })

  it('says why the provider did not connect the service, back in the builder', async () => {
    sessionStorage.setItem(
      'area.builder.draft',
      JSON.stringify({ path: '/workflows/new', service: 'gmail', draft: { name: 'Kept', reactions: [] } }),
    )
    builder({ 'GET /api/connections': connectedTo('github') })
    const router = renderApp('/services?service=gmail&error=connection.consent_refused')

    expect(await screen.findByRole('alert')).toHaveTextContent('Gmail was not connected. You refused the access.')
    expect(router.state.location.pathname).toBe('/workflows/new')
    expect(screen.getByRole('textbox', { name: 'Name' })).toHaveValue('Kept')
  })

  it('leaves on the services page a return from a service the builder did not ask for', async () => {
    sessionStorage.setItem(
      'area.builder.draft',
      JSON.stringify({ path: '/workflows/new', service: 'gmail', draft: { name: 'Kept', reactions: [] } }),
    )
    builder({ 'GET /api/connections': connectedTo('github', 'gmail') })
    const router = renderApp('/services?service=github')
    expect(await screen.findByText('GitHub is connected.')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/services')
  })

  it.each([
    ['a condition without branches', { name: 'Kept', reactions: [], condition: { id: 'node_1', type: 'core.condition' } }],
    ['a reaction without type', { name: 'Kept', reactions: [{ id: 'node_1' }] }],
    ['a trigger that is not a step', { name: 'Kept', reactions: [], trigger: 'github' }],
  ])('leaves on the services page a kept draft with %s, which no builder can draw', async (_, draft) => {
    sessionStorage.setItem('area.builder.draft', JSON.stringify({ path: '/workflows/new', service: 'gmail', draft }))
    builder({ 'GET /api/connections': connectedTo('github', 'gmail') })
    const router = renderApp('/services?service=gmail')
    expect(await screen.findByText('Gmail is connected.')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/services')
  })

  it('never follows a kept path outside the builder', async () => {
    sessionStorage.setItem(
      'area.builder.draft',
      JSON.stringify({ path: '//evil.example/x', service: 'gmail', draft: { name: 'Kept', reactions: [] } }),
    )
    builder({ 'GET /api/connections': connectedTo('github', 'gmail') })
    const router = renderApp('/services?service=gmail')
    expect(await screen.findByText('Gmail is connected.')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/services')
  })

  it('is in French end to end', async () => {
    await i18n.changeLanguage('fr')
    const user = userEvent.setup()
    builder()
    renderApp('/workflows/new')
    await press(user, 'Choisir un déclencheur')
    const english = (element: Element) => element.closest('[lang]')?.getAttribute('lang')
    // The catalogue comes from the server in English: a screen reader reads it so.
    for (const item of await screen.findAllByRole('menuitem')) {
      expect(english(within(item).getByText(/./))).toBe('en')
    }
    await choose(user, 'A pull request is opened')
    expect(english(screen.getByRole('heading', { level: 2, name: 'A pull request is opened' }))).toBe('en')
    expect(english(screen.getByText('A pull request is opened.'))).toBe('en')
    expect(english(screen.getByRole('button', { name: 'A pull request is opened' }))).toBe('en')
    expect(english(screen.getByText('What repository holds.'))).toBe('en')
    expect(screen.getByRole('textbox', { name: 'repository (requis)' })).toHaveAccessibleDescription('What repository holds.')
    await press(user, 'Ajouter une étape')
    await choose(user, 'Condition')
    await press(user, 'Ajouter une réaction si vrai')
    const condition = await screen.findByRole('menuitem', { name: /^Condition/ })
    expect(condition).toHaveTextContent('Un workflow a une condition au plus.')
    await user.keyboard('{Escape}')
    expect(screen.getByRole('button', { name: 'Enregistrer' })).toBeInTheDocument()
    expect(screen.getByRole('region', { name: 'Étapes du workflow' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Zoomer' })).toBeInTheDocument()
  })
})
