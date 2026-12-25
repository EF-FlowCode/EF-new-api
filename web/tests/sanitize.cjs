// scripts/docker-check.sh web-sanitize runs the installed browser bundle offline.
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { chromium } = require('playwright')

async function checkStyleTools() {
  const prettier = require('prettier')
  const filepath = 'src/components/style-probe.tsx'
  const options = { ...(await prettier.resolveConfig(filepath)), filepath }
  const input = "import { z } from 'zod'\nimport { memo } from 'react'\nexport const View = () => <div className='p-2 flex'/>"
  const formatted = await prettier.format(input, options)
  assert.ok(formatted.indexOf("from 'react'") < formatted.indexOf("from 'zod'"))
  assert.match(formatted, /className='flex p-2'/)
  assert.equal(await prettier.format(formatted, options), formatted)

  const postcss = require('postcss')
  const tailwind = require('@tailwindcss/postcss')
  const from = path.resolve('src/styles/index.css')
  const source = fs.readFileSync(from, 'utf8')
  const { css } = await postcss([tailwind()]).process(source, { from })
  assert.ok(css.includes('animate-accordion-down'))
  assert.ok(!css.includes('shadcn/tailwind.css'))
  console.log('PASS application CSS, accordion animation, import order and class sorting')
}

async function checkWebDependencies(page) {
  // Use real CSS, fonts and lazy diagram chunks, without a network server.
  await page.route('https://fixture.invalid/**', (route) => {
    const file = new URL(route.request().url()).pathname
    if (file === '/') {
      return route.fulfill({
        contentType: 'text/html',
        body: '<!doctype html><link rel="stylesheet" href="/katex/dist/katex.min.css"><body></body>',
      })
    }
    if (!/^\/(katex|mermaid)\/dist\/[\w./-]+$/.test(file)) return route.abort()
    return route.fulfill({ path: path.join('node_modules', file) })
  })
  await page.goto('https://fixture.invalid/')
  await page.addScriptTag({ path: 'node_modules/katex/dist/katex.min.js' })
  const math = await page.evaluate(async () => {
    const options = { trust: false, strict: 'ignore', throwOnError: false, output: 'htmlAndMathml' }
    const render = (text, displayMode) => window.katex.renderToString(text, { ...options, displayMode })
    document.body.innerHTML =
      render('x^2', false) + render('\\frac{a}{b}', true) +
      render('\\href{https://example.invalid/}{link}', false)
    const fonts = await document.fonts.load('16px KaTeX_Main')
    return {
      version: window.katex.version,
      blocks: document.querySelectorAll('.katex-display').length,
      mathml: document.querySelectorAll('math').length,
      links: document.querySelectorAll('a').length,
      fonts: fonts.length,
      family: getComputedStyle(document.querySelector('.katex')).fontFamily,
    }
  })
  assert.equal(math.blocks, 1)
  assert.equal(math.mathml, 3)
  assert.equal(math.links, 0)
  assert.ok(math.fonts > 0)
  assert.match(math.family, /KaTeX_Main/)
  const diagram = await page.evaluate(async () => {
    const { default: mermaid } = await import('/mermaid/dist/mermaid.esm.min.mjs')
    mermaid.initialize({ startOnLoad: false, securityLevel: 'strict', suppressErrorRendering: true })
    const { svg } = await mermaid.render('math-flow', 'flowchart LR\n A["$$x^2$$"] --> B[Done]')
    return svg.includes('<svg') && svg.includes('katex') && svg.includes('Done')
  })
  assert.equal(diagram, true)
  console.log('PASS Chromium KaTeX', math.version, 'fonts, MathML, trust and Mermaid')
}

async function main() {
  await checkStyleTools()
  const playwright = require('playwright/package.json').version
  const mysql2 = require('mysql2/package.json').version
  assert.equal(playwright, '1.66.0')
  assert.equal(mysql2, '3.27.0')
  assert.equal(typeof require('mysql2/promise').createConnection, 'function')
  const browser = await chromium.launch({ headless: true })
  try {
    assert.equal(browser.version(), '160.0.8195.19')
    console.log('UI tools', process.platform, process.arch, process.version,
      'Playwright', playwright, 'Chromium', browser.version(), 'mysql2', mysql2)
    const page = await browser.newPage()
    await page.setContent('<!doctype html><body></body>')
    await page.addScriptTag({ path: 'node_modules/dompurify/dist/purify.min.js' })
    const result = await page.evaluate(() => {
      const content = '<p><strong>Help</strong> <a href="/docs">Docs</a></p><script type="application/json">{}</script>'
      document.body.innerHTML = window.DOMPurify.sanitize(content)
      return {
        version: window.DOMPurify.version,
        supported: window.DOMPurify.isSupported,
        heading: document.querySelector('strong')?.textContent,
        href: document.querySelector('a')?.getAttribute('href'),
        scriptCount: document.body.querySelectorAll('script').length,
      }
    })
    assert.equal(result.supported, true)
    assert.equal(result.heading, 'Help')
    assert.equal(result.href, '/docs')
    assert.equal(result.scriptCount, 0)
    console.log('PASS Chromium DOMPurify', result.version)
    await checkWebDependencies(page)
  } finally {
    await browser.close()
  }
}

main().catch((err) => {
  console.error(err)
  process.exitCode = 1
})
