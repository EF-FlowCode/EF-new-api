/*
 * eflow: offsets for `position: fixed` elements rendered inside a containing
 * block other than the viewport.
 *
 * Fixed elements are positioned against the viewport unless an ancestor has a
 * transform, filter, perspective, backdrop-filter, `contain: paint/layout` or a
 * matching `will-change`; then that ancestor is the containing block and the
 * element also scrolls with it. Radix DialogContent keeps a centering
 * translate, and SheetContent has a transform while its entry animation runs,
 * so overlays that must stay inside them (to remain part of the modal) convert
 * viewport coordinates with this offset.
 */

export type FixedOffset = { x: number; y: number }

const NO_OFFSET: FixedOffset = { x: 0, y: 0 }

function establishesFixedContainingBlock(style: CSSStyleDeclaration): boolean {
  const has = (value: string | null | undefined) =>
    Boolean(value) && value !== 'none'
  if (has(style.transform) || has(style.perspective) || has(style.filter)) {
    return true
  }
  if (has(style.getPropertyValue('backdrop-filter'))) return true
  const contain = style.getPropertyValue('contain') || ''
  if (/\b(paint|layout|strict|content)\b/.test(contain)) return true
  const willChange = style.getPropertyValue('will-change') || ''
  return /\b(transform|perspective|filter)\b/.test(willChange)
}

/** The nearest ancestor (or the element itself) that fixed descendants use. */
export function findFixedContainingBlock(
  element: Element | null
): HTMLElement | null {
  let current: Element | null = element
  while (
    current &&
    current !== document.body &&
    current !== document.documentElement
  ) {
    if (
      current instanceof HTMLElement &&
      establishesFixedContainingBlock(window.getComputedStyle(current))
    ) {
      return current
    }
    current = current.parentElement
  }
  return null
}

/**
 * Subtract the result from viewport coordinates to get the `left` / `top` of a
 * fixed element mounted under `element`. Zero when the viewport is the
 * containing block.
 */
export function getFixedContainingBlockOffset(
  element: Element | null
): FixedOffset {
  const block = findFixedContainingBlock(element)
  if (!block) return NO_OFFSET
  const rect = block.getBoundingClientRect()
  return {
    x: rect.left + block.clientLeft - block.scrollLeft,
    y: rect.top + block.clientTop - block.scrollTop,
  }
}
