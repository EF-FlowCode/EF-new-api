// eflow: 侧栏「设置模式」浏览器验收（真实组件 + 中文文案 + 全站样式，接口本地模拟）。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const { chromium } = require('playwright');
assert(fs.existsSync('/.dockerenv'), 'Run inside Docker');
const dir = '/src/.settings-sidebar-test';
const bundle = fs.readFileSync(`${dir}/settings-sidebar.js`);
const css = fs.readFileSync(`${dir}/app.css`);
const server = http.createServer((req, res) => {
  if (req.url === '/fixture.js') { res.setHeader('Content-Type', 'text/javascript'); return res.end(bundle); }
  if (req.url === '/app.css') { res.setHeader('Content-Type', 'text/css'); return res.end(css); }
  if (req.url.startsWith('/api/')) { res.setHeader('Content-Type', 'application/json'); return res.end('{"success":true,"data":{}}'); }
  res.setHeader('Content-Type', 'text/html');
  res.end('<!doctype html><html lang="zh" data-theme="cinnabar"><head><meta name="viewport" content="width=device-width, initial-scale=1.0"><link rel="stylesheet" href="/app.css"></head><body><div id="root"></div><script type="module" src="/fixture.js"></script></body></html>');
});
const settled = (page) => page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running'));
const current = (page) => page.locator('#current').textContent();
let browser;
(async () => {
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const base = `http://127.0.0.1:${server.address().port}`;
  browser = await chromium.launch({ headless: true });
  const errors = [];

  // —— 电脑宽度 ——
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  page.on('pageerror', (e) => errors.push(e.message));
  await page.goto(`${base}/`);
  await page.locator('#current').waitFor();
  const sidebar = page.locator('[data-sidebar="sidebar"]').first();
  // 侧栏切成设置分类：7 个领域 + 其他；运营页（渠道等）不在
  for (const title of ['站点与内容', '网关', '财务', '工单与邮件', '安全', '监控与运维', '其他']) {
    await sidebar.getByText(title, { exact: true }).waitFor();
  }
  assert.equal(await sidebar.getByRole('link', { name: '渠道', exact: true }).count(), 0);
  await sidebar.getByRole('link', { name: '返回管理后台' }).waitFor();
  // 当前页高亮；页面内不再有第二列导航
  assert.equal(await sidebar.locator('[data-active="true"]').innerText(), '公告与通知');
  assert.equal(await page.getByRole('navigation', { name: '设置' }).count(), 0);
  // 页面标题 + 同页页签（公告 / 系统公告）
  await page.getByRole('heading', { name: '公告与通知', level: 1 }).waitFor();
  await page.getByRole('button', { name: '系统公告' }).click();
  await page.waitForFunction(() => document.getElementById('current')?.textContent === 'maintenance/notice');
  assert.equal(await sidebar.locator('[data-active="true"]').innerText(), '公告与通知');
  await settled(page);
  await page.screenshot({ path: `${dir}/1-desktop.png` });

  // 合并后的页：注册与登录有 5 个页签；模型定价只有 1 个分区，不显示页签
  await sidebar.getByRole('link', { name: '注册与登录', exact: true }).click();
  await page.waitForFunction(() => document.getElementById('current')?.textContent === 'auth/basic-auth');
  for (const tab of ['基本身份验证', 'OAuth 集成', '自定义 OAuth', '通行密钥认证', '机器人保护']) {
    await page.getByRole('button', { name: tab, exact: true }).waitFor();
  }
  await sidebar.getByRole('link', { name: '模型定价', exact: true }).click();
  await page.waitForFunction(() => document.getElementById('current')?.textContent === 'models/ratio');
  assert.equal(await page.getByRole('button', { name: '模型定价', exact: true }).count(), 0);

  // 侧栏搜索：按分区名找到所在页（单个命中时直接跳到该分区）
  const search = sidebar.getByRole('searchbox', { name: '搜索设置' });
  await search.fill('分组倍率');
  await sidebar.getByRole('link', { name: '分组倍率与客户等级' }).waitFor();
  assert.equal(await sidebar.getByRole('link', { name: '模型定价' }).count(), 0);
  await search.fill('SMTP');
  await sidebar.getByRole('link', { name: '邮件', exact: true }).click();
  await page.waitForFunction(() => document.getElementById('current')?.textContent === 'integrations/email');
  await search.fill('zzzz-none');
  await sidebar.getByText('没有匹配的设置', { exact: true }).waitFor();
  await search.fill('');

  // 返回管理后台：侧栏回到运营菜单
  await sidebar.getByRole('link', { name: '返回管理后台' }).click();
  await page.waitForFunction(() => document.getElementById('current')?.textContent === 'channels');
  await sidebar.getByRole('link', { name: '渠道', exact: true }).waitFor();
  assert.equal(await sidebar.getByRole('link', { name: '返回管理后台' }).count(), 0);
  await sidebar.getByRole('link', { name: '设置', exact: true }).waitFor();
  await page.screenshot({ path: `${dir}/2-desktop-admin.png` });

  // —— 手机宽度：汉堡菜单打开就是设置分类，跳转后自动收起 ——
  const phone = await browser.newPage({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true });
  phone.on('pageerror', (e) => errors.push(e.message));
  await phone.goto(`${base}/?start=/system-settings/auth/passkey`);
  await phone.locator('#current').waitFor();
  await phone.getByRole('heading', { name: '注册与登录', level: 1 }).waitFor();
  await phone.screenshot({ path: `${dir}/3-phone.png` });
  await phone.getByRole('button', { name: 'open sidebar' }).click();
  const sheet = phone.getByRole('dialog');
  await sheet.getByRole('link', { name: '返回管理后台' }).waitFor();
  await settled(phone);
  await phone.screenshot({ path: `${dir}/4-phone-menu.png` });
  await sheet.getByRole('link', { name: '模型参数', exact: true }).click();
  await phone.waitForFunction(() => document.getElementById('current')?.textContent === 'models/global');
  await sheet.waitFor({ state: 'detached' });

  assert.deepEqual(errors, []);
  console.log('PASS: settings sidebar mode (domains/pages in sidebar, highlight, page tabs, merged pages, search, back to admin, phone menu)');
})().catch((e) => { console.error(e); process.exitCode = 1; }).finally(async () => { await browser?.close(); server.close(); });
