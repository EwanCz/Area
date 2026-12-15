import { json } from '../../test/app'
import { serve } from '../fixtures'

const param = (name: string, type: string, required: boolean, extra: object = {}) => ({
  name,
  type,
  required,
  secret: false,
  description: `What ${name} holds.`,
  ...extra,
})

const operators = ['equals', 'not_equals', 'contains', 'starts_with', 'ends_with', 'greater_than', 'less_than', 'greater_or_equal', 'less_or_equal', 'is_empty']

/**
 * The catalogue as the server serves it for the MVP workflow
 * (back/internal/connectors): the same types, parameters and keys.
 */
export const mvpAbout = () =>
  json(200, {
    version: '1.0',
    services: [
      {
        id: 'github',
        name: 'GitHub',
        description: '',
        auth: 'oauth2',
        nodes: [
          {
            type: 'github.pull_request_opened',
            kind: 'action',
            name: 'A pull request is opened',
            description: 'A pull request is opened.',
            params: [param('repository', 'string', true, { picker: 'github.repositories' })],
            keys: ['author', 'base_branch', 'draft', 'number', 'repository', 'title', 'url'],
            detection: 'webhook',
          },
          {
            type: 'github.comment_pull_request',
            kind: 'reaction',
            name: 'Comment on a pull request',
            description: 'Writes a comment.',
            params: [param('repository', 'string', true, { picker: 'github.repositories' }), param('number', 'number', true), param('text', 'string', true)],
            keys: ['comment_url'],
          },
        ],
      },
      {
        id: 'gmail',
        name: 'Gmail',
        description: '',
        auth: 'oauth2',
        nodes: [
          {
            type: 'gmail.send_email',
            kind: 'reaction',
            name: 'Send an email',
            description: 'Sends an email from your Gmail account.',
            params: [param('to', 'string', true), param('subject', 'string', true), param('body', 'string', false)],
            keys: ['message_id'],
          },
        ],
      },
      {
        id: 'core',
        name: 'Core',
        description: '',
        auth: 'none',
        nodes: [
          {
            type: 'core.condition',
            kind: 'condition',
            name: 'Condition',
            description: 'Compares two values.',
            params: [param('left', 'any', true), param('operator', 'string', true, { options: operators }), param('right', 'any', false)],
            keys: ['result'],
          },
        ],
      },
    ],
  })

/** The MVP workflow of docs/architecture/persistence-model.md. */
export const mvpDefinition = {
  trigger: { id: 'trigger', type: 'github.pull_request_opened', params: { repository: 'EwanCz/Area' } },
  reactions: [],
  condition: {
    id: 'node_1',
    type: 'core.condition',
    params: { left: '{{ trigger.base_branch }}', operator: 'equals', right: 'main' },
    then: [
      { id: 'node_2', type: 'gmail.send_email', params: { to: 'me@example.com', subject: '{{ trigger.title }}' } },
      {
        id: 'node_3',
        type: 'github.comment_pull_request',
        params: { repository: '{{ trigger.repository }}', number: '{{ trigger.number }}', text: 'Thanks @{{ trigger.author }}' },
      },
    ],
    else: [],
  },
}

/** What GET /connections answers when the user connected these services. */
export const connectedTo =
  (...services: string[]) =>
  () =>
    json(200, { items: services.map((service) => ({ service, status: 'connected', connectedAt: '2026-12-14T10:00:00Z' })) })

type Handlers = Parameters<typeof serve>[0]

/** A server for the builder: the MVP catalogue, GitHub and Gmail connected; handlers change or add. */
export const builder = (handlers: Handlers = {}) =>
  serve({ 'GET /api/about.json': mvpAbout, 'GET /api/connections': connectedTo('github', 'gmail'), ...handlers })
