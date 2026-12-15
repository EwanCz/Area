import { useRef } from 'react'

/**
 * For a menu whose item moves the focus somewhere else once chosen: Radix puts
 * it back on the menu's button when the menu closes, which `onCloseAutoFocus`
 * prevents only after a choice. Escape still goes back to the button.
 */
export function useFocusAfterChoice() {
  const next = useRef<() => void>(undefined)
  return {
    /** Called from an item's `onSelect`: where the focus goes once the menu has closed. */
    then: (focus: () => void) => {
      next.current = focus
    },
    onCloseAutoFocus: (event: Event) => {
      const focus = next.current
      next.current = undefined
      if (focus !== undefined) {
        event.preventDefault()
        focus()
      }
    },
  }
}
