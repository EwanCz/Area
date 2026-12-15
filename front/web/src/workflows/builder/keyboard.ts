import { screen } from '@testing-library/react'
import { type UserEvent } from '@testing-library/user-event'

/** Presses Tab until `element` has the focus: it fails when the keyboard cannot reach it. */
export async function tabTo(user: UserEvent, element: HTMLElement) {
  for (let i = 0; i < 100; i++) {
    if (document.activeElement === element) {
      return
    }
    await user.tab()
  }
  throw new Error(`Tab never reaches ${element.outerHTML.slice(0, 120)}`)
}

/** Reaches a button with Tab and presses Enter on it. */
export async function press(user: UserEvent, name: string, index = 0) {
  const button = (await screen.findAllByRole('button', { name }))[index]
  if (button === undefined) throw new Error(`no button ${name}`)
  await tabTo(user, button)
  await user.keyboard('{Enter}')
}

/** Moves down an open menu with the arrow keys to `name`, and chooses it with Enter. */
export async function choose(user: UserEvent, name: string) {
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
export async function type(user: UserEvent, name: string, text: string) {
  await tabTo(user, await screen.findByRole('textbox', { name }))
  await user.keyboard(text)
}
