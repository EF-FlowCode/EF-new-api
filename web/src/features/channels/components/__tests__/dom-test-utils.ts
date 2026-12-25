/* eflow: small helpers for component tests (bun test + node:test). */
import assert from 'node:assert/strict'

export type Spy<A extends unknown[]> = ((...args: A) => void) & {
  calls: A[]
  last: () => A | undefined
}

/** Records every call; `calls` holds the argument lists in order. */
export function spy<A extends unknown[] = unknown[]>(): Spy<A> {
  const calls: A[] = []
  const fn = (...args: A) => {
    calls.push(args)
  }
  return Object.assign(fn, {
    calls,
    last: () => calls[calls.length - 1],
  })
}

/**
 * Asserts focus without handing DOM nodes to assert.equal, whose diff of two
 * elements takes seconds and pushes waitFor past its timeout.
 */
export function assertFocused(element: Element | null | undefined) {
  const active = document.activeElement
  if (active === element) return
  const describe = (node: Element | null | undefined) =>
    node
      ? `${node.tagName.toLowerCase()}${node.getAttribute('aria-label') ? `[aria-label="${node.getAttribute('aria-label')}"]` : ''}`
      : String(node)
  assert.fail(`expected focus on ${describe(element)}, got ${describe(active)}`)
}
