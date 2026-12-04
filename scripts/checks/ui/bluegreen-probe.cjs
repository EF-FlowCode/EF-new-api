// Blue-green coexistence probe. Runs inside the isolated rehearsal network and
// is driven stage by stage by bluegreen-integration.py through a local control
// port: the harness POSTs /stage/<signal> (via bluegreen-stage.cjs) and the
// response is sent only when the probe reaches its next checkpoint, or fails.
// No stage has a guessed timeout; a dead probe fails the harness call at once.
const fs = require('node:fs');
const http = require('node:http');
const assert = require('node:assert/strict');
const { createHash } = require('node:crypto');
const { chromium } = require('playwright');
const mysql = require('mysql2/promise');
const c = JSON.parse(fs.readFileSync('/work/input.json', 'utf8'));
assert(fs.existsSync('/.dockerenv'));
const output = '/work/output'; fs.mkdirSync(output, {recursive:true});
let db, browser, cookie, polling = true, stream, streamReader, failure = null;
const probes = [], errors = [], report = {result:'running'};
const pause = ms => new Promise(r => setTimeout(r, ms));

// --- stage control -------------------------------------------------------
let pendingResponse = null, signalWaiter = null;
const queuedSignals = [];
function respond(status, body) {
  const res = pendingResponse; pendingResponse = null;
  if (res) { res.writeHead(status, {'Content-Type':'application/json'}); res.end(JSON.stringify(body)); }
}
const control = http.createServer((req, res) => {
  const match = /^\/stage\/([a-z-]+)$/.exec(req.url);
  if (req.method !== 'POST' || !match) { res.writeHead(404); res.end(); return; }
  if (failure) { res.writeHead(500, {'Content-Type':'application/json'}); res.end(JSON.stringify({error: failure})); return; }
  if (pendingResponse) { res.writeHead(409); res.end('{"error":"another stage call is pending"}'); return; }
  pendingResponse = res;
  if (signalWaiter) { const resolve = signalWaiter; signalWaiter = null; resolve(match[1]); } else queuedSignals.push(match[1]);
});
control.requestTimeout = 0; control.headersTimeout = 0; control.timeout = 0;
control.listen(9100, '127.0.0.1');
const nextSignal = () => queuedSignals.length ? Promise.resolve(queuedSignals.shift()) : new Promise(r => { signalWaiter = r; });
// Report a checkpoint to the waiting harness call, then wait for its next signal.
async function checkpoint(reached, expected) {
  respond(200, {reached});
  const signal = await nextSignal();
  assert.equal(signal, expected, 'unexpected stage signal after ' + reached);
}

// --- helpers ---------------------------------------------------------------
async function api(path, body, base=c.origin) {
  const r=await fetch(base+path,{method:body===undefined?'GET':'POST',headers:{'Content-Type':'application/json','New-Api-User':'2',...(cookie?{Cookie:cookie}:{})},body:body===undefined?undefined:JSON.stringify(body)});
  const data=await r.json(); assert.equal(data.success,true,JSON.stringify({path,status:r.status,data}));return data;
}
async function snapshot() {
  const [r]=await db.query("SELECT `key`,`value` FROM options ORDER BY `key`");
  return JSON.stringify(r);
}
async function schema() {
  const [r]=await db.query("SELECT TABLE_NAME,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT FROM information_schema.COLUMNS WHERE TABLE_SCHEMA='drill' ORDER BY TABLE_NAME,ORDINAL_POSITION");
  return JSON.stringify(r);
}
// Completeness and hashes of every retained asset are checked on disk by the
// harness. Over HTTP, a stratified sample (per image and file type: first,
// middle and last name) proves the gateway serves them with the right headers
// and content after the slot that built them has stopped.
function assetSample(manifests) {
  const picked = new Map();
  for (const manifest of manifests) {
    const groups = {};
    for (const name of Object.keys(manifest.assets).sort()) {
      const ext = (name.match(/\.([A-Za-z0-9]+)$/) || [, 'none'])[1].toLowerCase();
      (groups[ext] ||= []).push(name);
    }
    for (const names of Object.values(groups)) {
      for (const name of [names[0], names[Math.floor(names.length / 2)], names[names.length - 1]]) picked.set(name, manifest.assets[name]);
    }
  }
  return picked;
}
async function verifyArchivedAssets() {
  const manifests=JSON.parse(fs.readFileSync('/work/asset-manifests.json','utf8'));
  const sample=assetSample(manifests);
  let compressed=0, uncompressed=0;
  for(const [name,hash] of sample) {
    const response=await fetch(c.origin+'/'+name,{headers:{Connection:'close','Accept-Encoding':'gzip'}});
    assert.equal(response.status,200,name);
    assert.match(response.headers.get('cache-control'),/immutable/,name);
    if(name.endsWith('.js'))assert.match(response.headers.get('content-type'),/javascript/,name);
    if(name.endsWith('.css'))assert.match(response.headers.get('content-type'),/text\/css/,name);
    const body=Buffer.from(await response.arrayBuffer());
    assert.equal(createHash('sha256').update(body).digest('hex'),hash,name);
    if(/\.(js|css)$/.test(name)&&body.length>=1024) {
      assert.equal(response.headers.get('content-encoding'),'gzip',name);
      assert.match(response.headers.get('vary'),/Accept-Encoding/i,name);
      compressed++;
    } else uncompressed++;
  }
  assert(compressed>0);
  const missing=await fetch(c.origin+'/static/js/missing.1234567890.js');
  assert.equal(missing.status,404);assert.match(missing.headers.get('cache-control'),/no-store/);
  return {sampled:sample.size,compressed,uncompressed,images:manifests.map(m=>m.image),sampleContentHashesMatch:true};
}
async function context() {
  const ctx=await browser.newContext({viewport:{width:1440,height:1000},locale:'en',acceptDownloads:true});
  const pair=cookie.split('='); await ctx.addCookies([{name:pair.shift(),value:pair.join('='),url:c.origin}]);
  await ctx.addInitScript(user=>{localStorage.setItem('user',JSON.stringify(user));localStorage.setItem('uid',String(user.id));localStorage.setItem('i18nextLng','en')},(await api('/api/user/self')).data);
  await ctx.route('**/*',route=>route.request().url().startsWith(c.origin+'/')?route.continue():route.abort());
  return ctx;
}
const TICKET = 'bluegreen-drill-ticket';

// --- rehearsal ---------------------------------------------------------------
(async()=>{
  assert.equal(await nextSignal(),'start');
  db=await mysql.createConnection({...c.mysql,charset:'utf8mb4'});
  const login=await fetch(c.origin+'/api/user/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:'local_drill',password:c.password})});
  assert.equal((await login.json()).success,true); cookie=login.headers.get('set-cookie').split(';')[0];
  assert('0_Tools_Media' in (await api('/api/user/self/groups')).data);
  // One ticket gives the old tab a lazily loaded route with known content.
  await db.execute('INSERT INTO tickets (id,user_id,username,subject,type,status,priority,created_time,updated_time) VALUES (90011,2,?,?,?,1,2,1790000000,1790000000)',['local_drill',TICKET,'general']);
  const prices=await snapshot(), beforeSchema=await schema();
  await api('/api/channel/',{mode:'single',channel:{type:1,name:'bluegreen-mock',key:'local-only',base_url:c.upstream,models:'qwen3.5-omni-flash',group:'0_Tools_Media',status:1,priority:99999}});
  await api('/api/token/',{name:'bluegreen-drill',remain_quota:1000000,expired_time:-1,group:'0_Tools_Media'});
  // Web instances refresh the shared channel cache once per configured second.
  await pause(2500);
  const [[token]]=await db.query('SELECT `key`,id FROM tokens WHERE user_id=2 ORDER BY id DESC LIMIT 1');
  const [[before]]=await db.query('SELECT quota,used_quota FROM users WHERE id=2');
  stream=await fetch(c.origin+'/v1/chat/completions',{method:'POST',headers:{'Content-Type':'application/json',Authorization:'Bearer sk-'+token.key},body:JSON.stringify({model:'qwen3.5-omni-flash',messages:[{role:'user',content:'hello'}],stream:true,stream_options:{include_usage:true}})});
  if(stream.status!==200)throw Error('Old stream setup: '+stream.status+' '+await stream.text());assert.equal(stream.headers.get('x-new-api-instance'),c.blue);
  const reader=streamReader=stream.body.getReader();let text=new TextDecoder().decode((await reader.read()).value);assert(text.includes('hello'));
  browser=await chromium.launch({headless:true});
  const oldContext=await context(), oldPage=await oldContext.newPage();
  const oldScripts=[]; oldPage.on('request',r=>{if(r.resourceType()==='script')oldScripts.push(r.url())});
  await oldPage.goto(c.origin+'/pricing');
  await oldPage.getByPlaceholder(/Search/i).first().waitFor();
  await oldPage.getByPlaceholder(/Search/i).first().fill('unsaved-bluegreen-draft');
  const oldErrors=[];oldPage.on('pageerror',e=>oldErrors.push(e.message));
  const health=(async()=>{while(polling){try{const r=await fetch(c.origin+'/api/status',{headers:{Connection:'close'},signal:AbortSignal.timeout(4000)});probes.push({status:r.status,instance:r.headers.get('x-new-api-instance')});}catch(e){probes.push({error:e.message});}await pause(500);}})();

  await checkpoint('ready','switched');
  await api('/api/user/self');await api('/api/user/self/groups');
  const oldDirect=await api('/api/user/self',undefined,'http://'+c.blue+':3000');assert.equal(oldDirect.data.id,2);
  report.originalCookieAcceptedByBoth=true;
  assert.equal(await oldPage.getByPlaceholder(/Search/i).first().inputValue(),'unsaved-bluegreen-draft');
  report.oldPageDraftPreserved=true;
  const assetResults=[];for(const url of [...new Set(oldScripts)]){const r=await fetch(url,{headers:{Connection:'close'}});assetResults.push({path:new URL(url).pathname,status:r.status});}
  report.oldLoadedAssetsOnNewWeb=assetResults;
  // An actual SPA navigation exercises the old runtime's not-yet-loaded route.
  // The first search field is the shell navigation filter; clear the preserved
  // draft before selecting a route, otherwise every sidebar link is filtered out.
  await oldPage.getByPlaceholder(/Search/i).first().fill('');
  const failed=[];oldPage.on('response',r=>{if(r.status()>=400&&r.url().includes('/static/'))failed.push({path:new URL(r.url()).pathname,status:r.status()});});
  const link=oldPage.locator('a[href="/tickets"]').first();
  if(!await link.count())throw Error('Old-page navigation link absent');
  await link.click();
  await oldPage.waitForFunction(subject=>document.body.innerText.includes(subject),TICKET);
  await oldPage.screenshot({path:output+'/old-tab-after-switch.png',fullPage:true});
  assert.deepEqual(failed,[]);assert.deepEqual(oldErrors,[]);
  assert(assetResults.every(x=>x.status===200));
  report.oldTabNavigationWithoutReload=true;
  // Close old keepalive connections before using a new context against the active slot.
  await oldContext.close();
  const freshContext=await context(), page=await freshContext.newPage();page.setDefaultTimeout(20000);
  page.on('pageerror',e=>errors.push(e.message));
  const pageResponse=await page.goto(c.origin+'/pricing');assert.equal(pageResponse.headers()['x-new-api-instance'],c.green);
  await page.getByPlaceholder(/Search/i).first().waitFor();
  assert.deepEqual(errors,[]);await page.screenshot({path:output+'/new-page.png',fullPage:true});
  report.freshPageOnCandidate=true;
  await freshContext.close();
  await fetch(c.upstream+'/release');while(true){const part=await reader.read();if(part.done)break;text+=new TextDecoder().decode(part.value);}assert(text.includes('[DONE]'));
  for(let i=0;i<50;i++){const [[r]]=await db.query('SELECT COUNT(*) n FROM logs WHERE type=2 AND user_id=2');if(r.n===1)break;await pause(200);}
  const [[after]]=await db.query('SELECT quota,used_quota FROM users WHERE id=2');
  const [[logs]]=await db.query('SELECT COUNT(*) n,SUM(quota) quota FROM logs WHERE type=2 AND user_id=2');
  const [[tok]]=await db.query('SELECT used_quota FROM tokens WHERE id=?',[token.id]);
  assert.equal(logs.n,1);assert.equal(before.quota-after.quota,Number(logs.quota));assert.equal(tok.used_quota,Number(logs.quota));assert(Number(logs.quota)>0);
  report.originalSSE={completed:true,charges:logs.n,quota:Number(logs.quota),walletTokenLogAgree:true};
  assert.equal(await snapshot(),prices);assert.equal(await schema(),beforeSchema);
  report.schemaAndPricesUnchanged=true;

  await checkpoint('validated','drained');
  await api('/api/user/self');
  report.assetsAfterOldWebStopped=await verifyArchivedAssets();
  // Load a candidate page before rollback, then request a fresh lazy route after
  // the candidate slot has stopped. Browser route loading must remain usable.
  const rollbackContext=await context(), rollbackPage=await rollbackContext.newPage();
  const rollbackErrors=[];rollbackPage.on('pageerror',e=>rollbackErrors.push(e.message));
  await rollbackPage.goto(c.origin+'/pricing');
  await rollbackPage.getByPlaceholder(/Search/i).first().waitFor();

  await checkpoint('ready-rollback','rolled-back');
  await api('/api/user/self');
  report.rollbackCookieAccepted=true;
  report.assetsAfterCandidateStopped=await verifyArchivedAssets();
  await rollbackPage.locator('a[href="/tickets"]').first().click();
  await rollbackPage.waitForFunction(subject=>document.body.innerText.includes(subject),TICKET);
  assert.deepEqual(rollbackErrors,[]);
  report.newTabNavigationAfterRollback=true;
  await rollbackPage.screenshot({path:output+'/new-tab-after-rollback.png',fullPage:true});
  await rollbackContext.close();
  polling=false;await health;
  assert(probes.length>10);assert(probes.every(p=>p.status===200),JSON.stringify(probes.filter(p=>p.status!==200).slice(0,5)));
  assert(probes.some(p=>p.instance===c.blue)&&probes.some(p=>p.instance===c.green));
  report.health={requests:probes.length,failures:0,instances:[...new Set(probes.map(p=>p.instance))]};
  report.backendBlueGreen='passed';
  report.result='passed';
  fs.writeFileSync(output+'/report.json',JSON.stringify(report,null,2));
  respond(200,{reached:'done'});
})().catch(async error=>{
  report.result='failed';report.error=error.stack;
  if(browser){for(const ctx of browser.contexts()){for(const p of ctx.pages()){report.failurePage={url:p.url(),body:(await p.locator('body').innerText().catch(()=>'')).slice(-3500)};await p.screenshot({path:output+'/failure.png'}).catch(()=>{});}}}
  fs.writeFileSync(output+'/report.json',JSON.stringify(report,null,2));console.error(error);
  failure=String(error.stack||error).slice(0,4000);
  respond(500,{error:failure});
  process.exitCode=1;
}).finally(async()=>{
  polling=false;await fetch(c.upstream+'/release').catch(()=>{});
  if(streamReader)await streamReader.cancel().catch(()=>{});
  if(browser)await browser.close().catch(()=>{});
  if(db)await db.end().catch(()=>{});
  // A failure stays answerable until the harness has read it and stops us.
  if(failure)await pause(600000);
  control.close();
});
