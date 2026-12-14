import { fakeServer, json, user } from '../test/app'

const node = (type: string, kind: string, name: string) => ({ type, kind, name, description: '', params: [], keys: [] })

/** What GET /about.json answers in these tests: the names the screens show. */
export const about = () =>
  json(200, {
    version: '1.0',
    services: [
      { id: 'github', name: 'GitHub', description: '', auth: 'oauth2', nodes: [node('github.issue_opened', 'trigger', 'Issue opened')] },
      { id: 'gmail', name: 'Gmail', description: '', auth: 'oauth2', nodes: [node('gmail.send_email', 'reaction', 'Send an email')] },
      { id: 'core', name: 'Core', description: '', auth: 'none', nodes: [node('core.condition', 'condition', 'Condition')] },
    ],
  })

/** A workflow as the server answers it. */
export const workflow = (fields: object = {}) => ({
  id: 'w1',
  name: 'Issue to mail',
  enabled: false,
  blockedBy: [],
  definition: {
    trigger: { id: 'trigger', type: 'github.issue_opened' },
    reactions: [{ id: 'node_1', type: 'gmail.send_email', params: { to: 'me@example.com' } }],
  },
  createdAt: '2026-12-10T09:00:00Z',
  updatedAt: '2026-12-10T09:00:00Z',
  ...fields,
})

/** A page of a list as the server answers it. */
export const pageOf = (items: object[], total = items.length) => () => json(200, { items, total })

type Handlers = Parameters<typeof fakeServer>[0]

/** A server where the user is logged in and the catalogue is known; handlers add the rest. */
export const serve = (handlers: Handlers) =>
  fakeServer({ 'GET /api/users/me': () => json(200, user), 'GET /api/about.json': about, ...handlers })
