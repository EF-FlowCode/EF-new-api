/*
 * eflow: bun test 的 DOM 环境（bunfig.toml 的 [test] preload）。
 * 参照上游 web/src/test-setup.ts（vitest + jsdom），eflow 换成 bun test + happy-dom：
 * 测试仍按 node:test + node:assert 写，DOM 组件测试用 @testing-library/react。
 * 只注册 DOM 全局对象和浏览器 API 垫片，不加断言库；清理由各测试文件 afterEach(cleanup) 负责。
 */
import { GlobalRegistrator } from '@happy-dom/global-registrator'

if (!GlobalRegistrator.isRegistered) {
  GlobalRegistrator.register({ url: 'http://localhost/' })
}

// 测试里偏好减少动效：入场动画首帧会写 inline opacity: 0，可见性断言会跟动画抢时序。
Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: (query: string): MediaQueryList => ({
    matches:
      query.includes('prefers-reduced-motion') &&
      !query.includes('no-preference'),
    media: query,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  }),
})

// CodeMirror 量文字要用 Range 的几何 API；真实折行和滚动交给浏览器验收。
if (!Range.prototype.getClientRects) {
  Object.defineProperty(Range.prototype, 'getClientRects', {
    configurable: true,
    writable: true,
    value: () => [],
  })
}
if (!Range.prototype.getBoundingClientRect) {
  Object.defineProperty(Range.prototype, 'getBoundingClientRect', {
    configurable: true,
    writable: true,
    value: () => new DOMRect(),
  })
}

class ResizeObserverMock {
  observe(): void {}
  unobserve(): void {}
  disconnect(): void {}
}

Object.defineProperty(globalThis, 'ResizeObserver', {
  configurable: true,
  writable: true,
  value: ResizeObserverMock,
})

Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', {
  configurable: true,
  writable: true,
  value: () => undefined,
})

// 组件里的 t() 在测试中直接返回英文 key（与上游 test-setup 一致：en、空资源）。
// 动态导入：确保 DOM 全局对象注册之后才加载 React 相关模块。
const { default: i18next } = await import('i18next')
const { initReactI18next } = await import('react-i18next')
const { configure } = await import('@testing-library/react')

configure({ asyncUtilTimeout: 5000 })

await i18next.use(initReactI18next).init({
  lng: 'en',
  fallbackLng: 'en',
  resources: { en: { translation: {} } },
  interpolation: { escapeValue: false },
})
