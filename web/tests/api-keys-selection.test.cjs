const assert = require('node:assert/strict')
const fs = require('node:fs')
const http = require('node:http')
const { chromium } = require('playwright')

assert(fs.existsSync('/.dockerenv'), 'Run inside Docker')
const bundle = fs.readFileSync(
  '/src/.api-keys-selection-test/api-keys-selection.js'
)
const server = http.createServer((req, res) => {
  res.setHeader(
    'Content-Type',
    req.url === '/fixture.js' ? 'text/javascript' : 'text/html'
  )
  res.end(
    req.url === '/fixture.js'
      ? bundle
      : `<!doctype html><html><body>
    <style>button{min-width:30px;min-height:24px}td,th{padding:6px}
    [role=alertdialog]{background:white;border:1px solid;position:fixed;inset:10%;overflow:auto}
    [data-slot=alert-dialog-overlay]{position:fixed;inset:0;background:#0005}
    [data-slot=dropdown-menu-content]{background:white;border:1px solid}
    </style><div id="root"></div><div id="footer"></div><output id="deleted">[]</output>
    <script type="module" src="/fixture.js"></script></body></html>`
  )
})

let browser
;(async () => {
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  browser = await chromium.launch({ headless: true })
  const page = await browser.newPage({
    viewport: { width: 1600, height: 1000 },
  })
  const errors = []
  page.on('pageerror', (error) => errors.push(error.message))
  const ready = async (name = 'key-1') => {
    await page.getByRole('cell', { name, exact: true }).waitFor()
    await page.waitForFunction(
      () => !document.querySelector('div[aria-busy=true]')
    )
  }
  const open = async () => {
    await page.goto(`http://127.0.0.1:${server.address().port}/keys/`)
    await ready()
  }
  const row = (name) =>
    page
      .getByRole('row')
      .filter({ has: page.getByRole('cell', { name, exact: true }) })
  const select = async (name = 'key-1') =>
    row(name).getByRole('checkbox').check()
  const deleteButton = () =>
    page.getByRole('button', { name: 'Delete selected API keys', exact: true })
  const assertClear = async () => {
    assert.equal(
      await page.locator('tbody [role=checkbox][data-state=checked]').count(),
      0
    )
    assert.equal(await deleteButton().count(), 0)
  }

  // Page change clears immediately, cannot select placeholder rows, and does
  // not restore an old selection when returning through browser history.
  await open()
  await select()
  await page.evaluate(() => window.selectionFixture.hold())
  await page
    .getByRole('button', { name: 'Go to next page', exact: true })
    .click()
  await page.waitForFunction(() =>
    document.documentElement.dataset.request.includes('p=2')
  )
  await assertClear()
  assert.equal(await row('key-1').getByRole('checkbox').isDisabled(), true)
  assert.equal(
    await row('key-1').evaluate((node) => !!node.closest('[inert]')),
    true
  )
  await page.evaluate(() => window.selectionFixture.release())
  await ready('key-3')
  await assertClear()
  await page.goBack()
  await ready()
  await assertClear()

  // Server sorting clears the selection before the new order can be used.
  await select()
  await page.evaluate(() => window.selectionFixture.hold())
  await page.getByRole('button', { name: 'Name', exact: true }).click()
  await page.getByRole('menuitem', { name: 'Desc', exact: true }).click()
  await page.waitForFunction(() =>
    document.documentElement.dataset.request.includes('sort_by=name')
  )
  await assertClear()
  await page.evaluate(() => window.selectionFixture.release())
  await ready('key-4')
  await assertClear()

  // A filter transition also clears a selected row, even before HTTP completes.
  await open()
  await select()
  await page.evaluate(() => window.selectionFixture.hold())
  await page.getByPlaceholder('Filter by name or key...').fill('key-2')
  await page.getByPlaceholder('Filter by name or key...').press('Enter')
  await page.waitForFunction(() =>
    document.documentElement.dataset.request.includes('keyword=')
  )
  await assertClear()
  await page.evaluate(() => window.selectionFixture.release())
  await ready('key-2')
  await assertClear()

  // A status filter clears even a selected row that stays visible, so the
  // check covers the scope reset rather than rows dropping out of the model.
  await open()
  await select('key-2')
  await page.evaluate(() => window.selectionFixture.setStatus())
  await page
    .getByRole('cell', { name: 'key-1', exact: true })
    .waitFor({ state: 'detached' })
  await ready('key-2')
  await assertClear()
  // The filter is applied by the server, not to the current page only.
  assert.match(
    await page.evaluate(() => document.documentElement.dataset.request),
    /[?&]status=2(&|$)/
  )

  // Background refresh locks selected rows and bulk actions while the visible
  // page is stale, including keyboard interaction through the inert subtree.
  await open()
  await select()
  await page.evaluate(() => {
    window.selectionFixture.hold()
    void window.selectionFixture.refresh()
  })
  await page.waitForFunction(
    () => !!document.querySelector('div[aria-busy=true]')
  )
  assert.equal(await deleteButton().isDisabled(), true)
  assert.equal(await row('key-1').getByRole('checkbox').isDisabled(), true)
  // Clearing never adds a target, so it still works while the page is stale.
  await page
    .getByRole('button', { name: 'Clear selection', exact: true })
    .click()
  await assertClear()
  await page.evaluate(() => window.selectionFixture.release())
  await ready()
  await assertClear()
  await select()

  // Confirmation freezes identity and labels at open: a refreshed row at the
  // same position cannot replace the reviewed deletion target.
  await deleteButton().click()
  const dialog = page.getByRole('alertdialog')
  assert.equal(await dialog.getByText('key-1', { exact: true }).count(), 1)
  assert.equal(await dialog.getByText('ID: 1', { exact: true }).count(), 1)
  await page.evaluate(() => window.selectionFixture.replaceRows())
  assert.equal(await dialog.getByText('key-1', { exact: true }).count(), 1)
  assert.equal(
    await dialog.getByText('replacement-1', { exact: true }).count(),
    0
  )
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await page.waitForFunction(
    () => document.getElementById('deleted').textContent !== '[]'
  )
  assert.deepEqual(JSON.parse(await page.locator('#deleted').textContent()), [
    [1],
  ])
  await dialog.waitFor({ state: 'detached' })
  await ready('replacement-1')
  await assertClear()
  assert.deepEqual(errors, [])
  console.log(
    'PASS: API key selection: paging/history, sorting, keyword/status filters, pending refresh and clearing, frozen deletion targets'
  )
})()
  .catch((error) => {
    console.error(error)
    process.exitCode = 1
  })
  .finally(async () => {
    await browser?.close()
    server.close()
  })
