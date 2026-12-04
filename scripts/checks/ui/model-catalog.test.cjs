// Isolated component check. No application service, production API or database.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const { chromium } = require('playwright');
assert(fs.existsSync('/.dockerenv'), 'Run inside Docker');
const directory = '/src/.model-catalog-test';
const server = http.createServer((request, response) => {
  if (request.url.startsWith('/api/')) { response.writeHead(404); response.end(); return; }
  if (request.url === '/') {
    response.setHeader('Content-Type', 'text/html');
    response.end('<!doctype html><html><head><style>body{font-family:sans-serif}button,input,textarea{margin:4px} [role=dialog]{background:white;position:relative} [role=listbox]{background:white}</style></head><body><div id="root"></div><script type="module" src="/model-catalog.js"></script></body></html>');
    return;
  }
  const file = path.join(directory, path.basename(request.url));
  if (!fs.existsSync(file)) { response.writeHead(404); response.end(); return; }
  response.setHeader('Content-Type', file.endsWith('.js') ? 'text/javascript' : 'image/png');
  response.end(fs.readFileSync(file));
});
let browser;
(async () => {
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  browser = await chromium.launch({ headless: true });
  const page = await browser.newPage({ viewport: { width: 1280, height: 1000 } });
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  await page.addInitScript(() => localStorage.setItem('user', JSON.stringify({ id: 1, role: 100, username: 'fixture' })));
  await page.goto(`http://127.0.0.1:${server.address().port}`);
  await page.waitForFunction(() => document.querySelector('[data-testid=fallback] img')?.naturalWidth === 1);
  assert.equal(await page.getByTestId('hidden').innerHTML(), '');
  await page.getByText('Saved catalog rules preview', { exact: true }).waitFor();
  await page.getByRole('button', { name: 'Manage model catalog', exact: true }).click();
  const dialog = page.getByRole('dialog');
  const save = dialog.getByRole('button', { name: 'Save catalog', exact: true });
  assert(await save.isDisabled());
  assert.equal(await page.locator('#catalog-description').inputValue(), 'Existing manual description');
  await page.locator('#catalog-description').fill('Reviewed description');
  await dialog.getByRole('button', { name: 'Preview changes', exact: true }).click();
  assert(await page.locator('#catalog-description').isDisabled(), 'Editing must be frozen during preview');
  await save.waitFor();
  await page.waitForFunction(() => ![...document.querySelectorAll('button')].find((b) => b.textContent === 'Save catalog')?.disabled);
  await save.click();
  await page.waitForFunction(() => !!document.documentElement.dataset.saved);
  const saved = JSON.parse(await page.evaluate(() => document.documentElement.dataset.saved));
  assert.deepEqual(Object.keys(saved).sort(), ['document', 'revision']);
  assert.equal(saved.revision, 'initial');
  assert.equal(saved.document.profiles.hy4flash.description, 'Reviewed description');
  assert.equal(saved.document.profiles.hy4flash.modes.description, 'locked');
  await page.locator('#catalog-description').fill('Changed after preview');
  assert(await save.isDisabled());
  await dialog.getByRole('combobox', { name: 'Icon Mode', exact: true }).click();
  await page.getByRole('option', { name: 'Do not display', exact: true }).click();
  await dialog.getByRole('button', { name: 'Preview changes', exact: true }).click();
  await page.waitForFunction(() => ![...document.querySelectorAll('button')].find((b) => b.textContent === 'Save catalog')?.disabled);
  const preview = JSON.parse(await page.evaluate(() => document.documentElement.dataset.previewRequest));
  assert.equal(preview.document.profiles.hy4flash.modes.icon, 'hidden');
  await dialog.getByRole('button', { name: 'Check metadata source', exact: true }).click();
  await page.waitForFunction(() => JSON.parse(document.documentElement.dataset.previewRequest).document.sources.hy4flash);
  const source = JSON.parse(await page.evaluate(() => document.documentElement.dataset.previewRequest));
  assert.equal(source.document.profiles.hy4flash.description, 'Changed after preview');
  assert.equal(source.document.profiles.hy4flash.modes.icon, 'hidden');
  assert.equal(source.document.sources.hy4flash.description, 'New source candidate');
  assert.deepEqual(errors, []);
  console.log('PASS: catalog fallback, hidden icon, new-model preview, manual save, stale-preview invalidation, field locking and source proposal');
})().catch((error) => { console.error(error); process.exitCode = 1; }).finally(async () => { await browser?.close(); server.close(); });
