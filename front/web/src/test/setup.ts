import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { afterEach, vi } from 'vitest'
import i18n from '../i18n'

// React Flow measures its canvas with these, which jsdom lacks. Plain globals,
// not spies: restoreAllMocks would take a spy away after the first test.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.DOMMatrixReadOnly ??= class {
  m22 = 1
} as unknown as typeof DOMMatrixReadOnly

// The builder's first render (React Flow) takes more than the default second on
// a loaded machine, as when every test file runs at once. An element that never
// comes still fails, three seconds later.
configure({ asyncUtilTimeout: 3000 })

afterEach(async () => {
  cleanup()
  vi.restoreAllMocks()
  if (i18n.language !== 'en') {
    await i18n.changeLanguage('en')
  }
})
