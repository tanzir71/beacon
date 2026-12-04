// One real operator browser flow. No language/theme matrix, screenshots or public relay I/O.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const crypto = require('node:crypto');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  for (const name of ['BEACON_SEEDS_BROWSER_TEST_BINARY','BEACON_SEEDS_COMMAND_BINARY']) assert.ok(process.env[name],`${name} is required`);
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-seed-edit-'));
  let output = '', exited = false, browser, report;
  const child = spawn(process.env.BEACON_SEEDS_BROWSER_TEST_BINARY, ['-test.run=^TestContactsBrowserApplicationFixture$', '-test.v'], {
    env: {...process.env, BEACON_CONTACTS_BROWSER_DIRECTORY:directory}, windowsHide:true, stdio:['ignore','pipe','pipe'],
  });
  child.stdout.on('data', data => { output += data; }); child.stderr.on('data', data => { output += data; });
  const done = new Promise((resolve, reject) => { child.on('error', reject); child.on('exit', code => { exited = true; resolve(code); }); });
  try {
    let session;
    const deadline = Date.now() + 25000;
    while (!session) {
      assert.equal(exited, false, output); assert.ok(Date.now() < deadline, 'fixture startup');
      try { session = JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    const cli = (app, ...args) => JSON.parse(execFileSync(process.env.BEACON_SEEDS_COMMAND_BINARY, ['--lang','en',...args,'--state',app.State], {encoding:'utf8',windowsHide:true,timeout:10000}));
    const explicitLists = app => {
      const lists = cli(app,'network','seeds','list').lists, included = lists.filter(value=>value.included);
      assert.equal(included.length,1,'compiled default disappeared'); assert.equal(included[0].enabled,false,'fixture default was re-enabled');
      return lists.filter(value=>!value.included);
    };
    const readyUntil = Date.now()+10000;
    for (;;) {
      try { cli(session.a,'network','seeds','list'); cli(session.b,'network','seeds','list'); break; }
      catch (error) { if (!String(error.stderr).includes('503')) throw error; assert.ok(Date.now()<readyUntil,'seed owner readiness'); await delay(20); }
    }
    // Local signed-list management is available with internet transport disabled.
    cli(session.a,'network','paths','--mode','beacon');
    const owner = cli(session.a,'people','identity');
    const now = Math.floor(Date.now()/1000), manifestFile = path.join(directory,'manifest.json');
    await fs.writeFile(manifestFile,JSON.stringify({version:2,id:'owner-edit-smoke',name:'Relay edit smoke',issued_at:now,expires_at:now+3600,entries:[],internet_endpoints:['wss://a.example','wss://b.example']}));
    const bundle = cli(session.b,'network','seeds','sign',manifestFile), wire = JSON.stringify(bundle);
    browser = await chromium.launch({headless:true});
    const context = await browser.newContext({viewport:{width:1280,height:900},colorScheme:'light'});
    const page = await context.newPage(); page.setDefaultTimeout(10000);
    const requests = [], errors = [];
    page.on('request', request => requests.push(request)); page.on('pageerror', error => errors.push(String(error)));
    await page.goto(`${session.a.URL}/?lang=en#operator=${session.a.Token}`);
    await page.locator('nav a[href="#network"]').click();
    await page.locator('#seed-input').fill(wire);
    await page.locator('#seed-review-button').click();
    await page.locator('#seed-review').waitFor({state:'visible'});
    await page.locator('#seed-confirm').check(); await page.locator('#seed-import').click();
    await page.locator('#seed-lists article h4').filter({hasText:'Relay edit smoke'}).waitFor();
    const source = explicitLists(session.a)[0];
    const card = page.locator(`#seed-lists article[data-key="${source.key}"]`);
    await card.locator('[data-seed-action="edit"]').click();
    await page.locator('#seed-endpoints').fill('wss://edited.example');
    await page.getByRole('button',{name:'Prepare replacement for review',exact:true}).click();
    await page.locator('#seed-review').waitFor({state:'visible'});
    assert.ok((await page.locator('#seed-signers').innerText()).includes(owner.public_key),'owner signature is not visible');
    assert.ok((await page.locator('#seed-review').innerText()).includes('wss://edited.example'));
    assert.equal(explicitLists(session.a).length,1,'preparation approved a replacement');
    await page.locator('#seed-confirm').check();
    await page.locator('#seed-endpoints').fill('wss://renewed.example');
    assert.equal(await page.locator('#seed-import').isDisabled(),true,'edited endpoints retained approval');
    assert.equal(await page.locator('#seed-confirm').isChecked(),false);
    await page.getByRole('button',{name:'Prepare replacement for review',exact:true}).click();
    await page.locator('#seed-review').waitFor({state:'visible'});
    assert.ok((await page.locator('#seed-review').innerText()).includes('wss://renewed.example'));
    await page.locator('#seed-confirm').check(); await page.locator('#seed-import').click();
    await page.waitForFunction(key => document.querySelector(`#seed-lists article[data-key="${key}"] .seed-enabled`)?.textContent.includes('Disabled'),source.key);
    const lists = explicitLists(session.a);
    assert.equal(lists.length,2);
    assert.equal(lists.find(value=>value.key===source.key).enabled,false);
    const replacement = lists.find(value=>value.key!==source.key);
    assert.equal(replacement.enabled,true); assert.deepEqual(replacement.internet_endpoints,['wss://renewed.example']);
    assert.deepEqual(replacement.signers,[{public_key:owner.public_key,verified:true}]);
    assert.deepEqual(errors,[]);
    for (const request of requests) {
      const url = new URL(request.url()); assert.equal(url.origin,new URL(session.a.URL).origin,'outside browser request');
      if (!url.pathname.startsWith('/_beacon/api/')) assert.equal(request.headers()['x-beacon-operator'],undefined);
    }
    const asset = await page.request.get(`${session.a.URL}/_beacon/seeds.js`); assert.equal(asset.status(),200);
    report = {result:'passed',profile:{language:'en',preferred_color_scheme:'light',width:1280,height:900},source_signed_by_other_installation:true,owner_signature_visible:true,preparation_did_not_approve:true,typing_revoked_consent:true,old_source_disabled:true,replacement_enabled:true,browser_errors:0,outside_browser_requests:0,served_module_sha256:crypto.createHash('sha256').update(await asset.body()).digest('hex')};
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory,'stop'),'stop');
    let timer;
    try { assert.equal(await Promise.race([done,new Promise((_,reject)=>{timer=setTimeout(()=>{child.kill();reject(new Error('fixture shutdown did not join'));},15000);})]),0,output); }
    finally { clearTimeout(timer); }
    const relative = path.relative(await fs.realpath(os.tmpdir()),await fs.realpath(directory));
    assert.ok(relative && relative!=='..' && !relative.startsWith('..'+path.sep) && !path.isAbsolute(relative) && path.basename(directory).startsWith('beacon-seed-edit-'));
    await fs.rm(directory,{recursive:true});
  }
  report.fixture_joined = true;
  if (process.env.BEACON_SEED_EDIT_REPORT) await fs.writeFile(process.env.BEACON_SEED_EDIT_REPORT,JSON.stringify(report,null,2)+'\n');
  console.log('PASS single operator relay-edit browser flow, exact review/confirmation, source disable, local owner signature and joined fixture.');
})().catch(error=>{console.error(String(error.stack||error).replace(/operator=[a-f0-9]{64}/gi,'operator=[redacted]'));process.exitCode=1;});
