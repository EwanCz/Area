// Measures how SWR polls, for the run screen and the list screen of the Android client (ARE-178).
// It runs in Node with a simulated browser, not on a phone: what SWR does on a phone when the app
// goes to the background and comes back (`isVisible`, `initFocus`) is not measured here.
//
//   cd front/web && npm install      (React, SWR and jsdom are loaded from there: one copy of React)
//   node front/mobile/measurements/swr-polling.cjs
const path = require('node:path')
const { createRequire } = require('node:module')
const web = createRequire(path.join(__dirname, '..', '..', 'web', 'package.json'))

const { JSDOM } = web('jsdom')
const dom = new JSDOM('<!doctype html><div id="root"></div>', { url: 'http://localhost' })
globalThis.window = dom.window
globalThis.document = dom.window.document
globalThis.IS_REACT_ACT_ENVIRONMENT = false

const React = web('react')
const { createRoot } = web('react-dom/client')
const swr = web('swr')
const useSWR = swr.default
const { SWRConfig } = swr

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))
const clockStart = Date.now()
const now = () => Date.now() - clockStart

// Mounts a component that polls `key`. The component and the cache provider are created once per
// mount: a new component type or a new provider at each render would mount again, and SWR asks
// again when it mounts, which a re-render of the app does not.
const mount = (key, fetcher, options) => {
  const container = document.createElement('div')
  document.body.appendChild(container)
  const root = createRoot(container)
  const provider = () => new Map()
  const Probe = ({ opts }) => {
    useSWR(key, fetcher, opts)
    return null
  }
  const view = (opts) => React.createElement(SWRConfig, { value: { provider } }, React.createElement(Probe, { opts }))
  root.render(view(options))
  return { rerender: (opts) => root.render(view(opts)), unmount: () => root.unmount() }
}

// A fetcher that answers each call with the next status of `statuses`, the last one for good.
const statusFetcher = (statuses, calls) => async () => {
  const status = statuses[Math.min(calls.length, statuses.length - 1)]
  calls.push(now())
  return { status }
}

const isFinished = (data) => data && (data.status === 'succeeded' || data.status === 'failed')

const run = async () => {
  // 1. The interval function returns 0 once the run is finished.
  {
    const calls = []
    const given = []
    const interval = (data) => {
      given.push(data ? data.status : 'undefined')
      return isFinished(data) ? 0 : 50
    }
    const m = mount('run-stops', statusFetcher(['queued', 'running', 'running', 'succeeded'], calls), {
      refreshInterval: interval,
      dedupingInterval: 0,
    })
    await sleep(1000)
    console.log('1. A function returning 0 stops the polling')
    console.log('   requests in 1000 ms:', calls.length, '(statuses queued, running, running, succeeded)')
    console.log('   data given to the function, in order:', given.join(' | '))
    const before = calls.length
    // 2. A re-render after the stop, with the same function, a new function and a new options object.
    m.rerender({ refreshInterval: interval, dedupingInterval: 0 })
    await sleep(200)
    m.rerender({ refreshInterval: (data) => (isFinished(data) ? 0 : 50), dedupingInterval: 0 })
    await sleep(200)
    m.rerender({ refreshInterval: (data) => (isFinished(data) ? 0 : 50), dedupingInterval: 0, errorRetryCount: 0 })
    await sleep(200)
    console.log('2. Three re-renders after the stop (same function, new function, new options): new requests =', calls.length - before)
    m.unmount()
  }

  // 3. A function that returns 0 while the data is still undefined never starts the polling.
  const burst = async (label, interval) => {
    const calls = []
    const m = mount(label, statusFetcher(['running'], calls), { refreshInterval: interval, dedupingInterval: 0 })
    await sleep(600)
    m.unmount()
    console.log('3. ' + label + ': requests in 600 ms =', calls.length)
  }
  await burst('function returning 50 for undefined and for running', () => 50)
  await burst('function returning 0 for undefined, 50 afterwards', (data) => (data ? 50 : 0))

  // 4. One second between polls, with and without the default deduplication (2000 ms).
  const cadence = async (label, options, duration) => {
    const calls = []
    const started = now()
    const m = mount(label, statusFetcher(['running'], calls), options)
    await sleep(duration)
    m.unmount()
    console.log('4. ' + label + ': requests in ' + duration + ' ms =', calls.length, 'at +ms', calls.map((c) => c - started).join(', '))
  }
  await cadence('refreshInterval 1000, default dedupingInterval', { refreshInterval: 1000 }, 6500)
  await cadence('refreshInterval 1000, dedupingInterval 0', { refreshInterval: 1000, dedupingInterval: 0 }, 4500)
}

run().then(() => process.exit(0))
