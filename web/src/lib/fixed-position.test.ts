import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import {
  findFixedContainingBlock,
  getFixedContainingBlockOffset,
} from './fixed-position'

afterEach(() => {
  document.body.innerHTML = ''
})

function mount(outerStyle: string) {
  document.body.innerHTML = `<div id="outer" style="${outerStyle}"><div id="inner"><span id="leaf"></span></div></div>`
  return {
    outer: document.getElementById('outer') as HTMLElement,
    leaf: document.getElementById('leaf') as HTMLElement,
  }
}

describe('fixed containing block offset', () => {
  test('the viewport is the containing block when no ancestor transforms', () => {
    const { leaf } = mount('position: fixed; top: 0')
    assert.equal(findFixedContainingBlock(leaf), null)
    assert.deepEqual(getFixedContainingBlockOffset(leaf), { x: 0, y: 0 })
  })

  test('a transformed ancestor becomes the containing block, scroll included', () => {
    const { outer, leaf } = mount('transform: translateX(10px)')
    outer.getBoundingClientRect = () => new DOMRect(120, 80, 400, 300)
    outer.scrollTop = 0
    assert.equal(findFixedContainingBlock(leaf), outer)
    assert.deepEqual(getFixedContainingBlockOffset(leaf), { x: 120, y: 80 })
  })

  test('will-change: transform also counts', () => {
    const { outer, leaf } = mount('will-change: transform')
    assert.equal(findFixedContainingBlock(leaf), outer)
  })
})
