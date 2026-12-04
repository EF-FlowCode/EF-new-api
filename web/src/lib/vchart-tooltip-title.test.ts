import { DomTooltipHandler } from '@visactor/vchart'
import assert from 'node:assert/strict'
import { test } from 'node:test'

// eflow: 按上游 9eda50a32 的回归测试改写。仪表盘图表的提示框标题会显示用户名、令牌名、
// 模型名等用户可控文本；@visactor/vchart 2.1.6 起 DOM 提示框把标题按文本渲染（VChart#4640）。
// bun test 没有 DOM，这里只给提示框标题渲染用到的几个 DOM 接口做最小替身。
class FakeElement {
  children: FakeElement[] = []
  parentNode: FakeElement | null = null
  className = ''
  style: Record<string, string> = {}
  textContent = ''
  innerHTMLWrites: string[] = []
  classList = {
    add: (name: string) => {
      this.className = `${this.className} ${name}`.trim()
    },
  }

  constructor(readonly tagName: string) {}

  set innerHTML(value: string) {
    this.innerHTMLWrites.push(value)
  }

  get firstChild() {
    return this.children[0] ?? null
  }

  appendChild(child: FakeElement) {
    child.parentNode = this
    this.children.push(child)
    return child
  }

  insertBefore(child: FakeElement, ref: FakeElement) {
    child.parentNode = this
    this.children.splice(this.children.indexOf(ref), 0, child)
    return child
  }

  removeChild(child: FakeElement) {
    this.children = this.children.filter((c) => c !== child)
    return child
  }
}

function allElements(root: FakeElement): FakeElement[] {
  return [root, ...root.children.flatMap(allElements)]
}

class TitleRenderingTooltipHandler extends DomTooltipHandler {
  renderTitle(value: string): FakeElement {
    const root = new FakeElement('div')
    this._rootDom = root as unknown as HTMLElement
    this._domStyle = {
      panel: {},
      row: {},
      title: {},
      shape: {},
      key: {},
      value: {},
    } as unknown as typeof this._domStyle
    this._updateDomStringByCol({ title: { value }, content: [] })
    return root
  }
}

test('图表提示框标题里的 HTML 按文本显示，不被解析成标签', () => {
  const globals = globalThis as { document?: unknown }
  const original = globals.document
  globals.document = {
    createElement: (tag: string) => new FakeElement(tag),
  }
  try {
    const markupName = '<img src=x onerror=alert(1)><b>token</b>'
    const root = new TitleRenderingTooltipHandler().renderTitle(markupName)
    const elements = allElements(root)

    assert.ok(elements.some((el) => el.textContent === markupName))
    assert.deepEqual(
      elements.flatMap((el) => el.innerHTMLWrites),
      []
    )
  } finally {
    globals.document = original
  }
})
