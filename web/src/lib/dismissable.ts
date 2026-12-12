// Closes an overlay when the user presses Escape or clicks the backdrop itself.
export function dismissable(node: HTMLElement, close: () => void) {
  let onClose = close
  const handleClick = (event: MouseEvent) => {
    if (event.target === node) onClose()
  }
  const handleKey = (event: KeyboardEvent) => {
    if (event.key === 'Escape') onClose()
  }
  node.addEventListener('click', handleClick)
  window.addEventListener('keydown', handleKey)
  return {
    update(next: () => void) {
      onClose = next
    },
    destroy() {
      node.removeEventListener('click', handleClick)
      window.removeEventListener('keydown', handleKey)
    },
  }
}
