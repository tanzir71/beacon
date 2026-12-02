// Actual serve command -> config watcher -> transport, plus the built CLI.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { spawn, execFileSync } = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  assert.ok(process.env.BEACON_NETWORK_BROWSER_TEST_BINARY, 'set the race-built command test binary');
  assert.ok(process.env.BEACON_NETWORK_COMMAND_BINARY, 'set the actual command binary');
  assert.ok(process.env.BEACON_AXE, 'set the local axe script');
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-network-browser-'));
  let output = '', browser, exited = false;
  const child = spawn(process.env.BEACON_NETWORK_BROWSER_TEST_BINARY, ['-test.run=^TestNetworkBrowserApplicationFixture$', '-test.v'], {
    env: { ...process.env, BEACON_NETWORK_BROWSER_DIRECTORY: directory }, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
  });
  child.stdout.on('data', chunk => { output += chunk; });
  child.stderr.on('data', chunk => { output += chunk; });
  const done = new Promise((resolve, reject) => {
    child.on('error', reject);
    child.on('exit', code => { exited = true; resolve(code); });
  });
  try {
    let session;
    const deadline = Date.now() + 25000;
    while (!session) {
      assert.equal(exited, false, `network fixture exited: ${output}`);
      assert.ok(Date.now() < deadline, 'network fixture did not start');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    const cli = (...args) => JSON.parse(execFileSync(process.env.BEACON_NETWORK_COMMAND_BINARY, ['--lang', 'en', ...args, '--state', session.state], { encoding: 'utf8', windowsHide: true, timeout: 15000 }));
    browser = await chromium.launch({ headless: true });
    const context = await browser.newContext({ viewport: { width: 320, height: 900 }, isMobile: true, colorScheme: 'dark' });
    const page = await context.newPage();
    const scripts = [], requests = [], errors = [];
    page.on('request', request => { requests.push(request); if (request.resourceType() === 'script') scripts.push(new URL(request.url()).pathname); });
    page.on('pageerror', error => errors.push(String(error)));
    await page.goto(`${session.url}/?lang=en#operator=${session.token}`);
    await page.locator('nav a[href="#home"][aria-current]').waitFor();
    assert.equal(scripts.includes('/_beacon/network.js'), false, 'Home must not load Network');
    assert.equal(scripts.includes('/_beacon/lighthouse.js'), false, 'Home must not load lighthouse controls');
    await page.locator('nav a[href="#network"]').click();
    await page.locator('#delivery-mode').waitFor();
    const waitMode = async (mode, running) => {
      const limit = Date.now() + 10000;
      for (;;) {
        const response = await page.request.get(`${session.url}/_beacon/api/network/paths`);
        const facts = await response.json();
        if (facts.policy.mode === mode && facts.lan.running === running && (mode !== 'internet' || facts.dialing?.available === true)) return facts;
        assert.ok(Date.now() < limit, 'saved mode did not reach the real transport');
        await delay(50);
      }
    };
    const initialDialing=(await waitMode('automatic', true)).dialing;
    assert.equal(initialDialing.available,true);
    assert.equal(initialDialing.limits.connections,32);
    assert.equal(initialDialing.limits.lan_attempts_per_second,8);
    assert.deepEqual(initialDialing.limits.retry_seconds,[30,120,600,3600]);
    assert.equal(initialDialing.limits.retry_jitter_percent,20);
    await page.locator('details').filter({has:page.locator('#dial-state')}).locator('summary').click();
    await page.waitForFunction(()=>document.querySelector('#dial-state').textContent.startsWith('This transport run:'));
    assert.ok((await page.locator('#dial-state').innerText()).includes('from signed records'));
    const publicationLimit=Date.now()+10000;
    let recordFacts;
    while(!(recordFacts=cli('network','paths').dialing.records)?.available){assert.ok(Date.now()<publicationLimit,'current signed record missing');await delay(50);}
    assert.equal(recordFacts.limits.requests_per_peer,4);
    assert.equal(recordFacts.limits.requests_global,16);
    assert.equal(recordFacts.limits.frame_bytes,65536);
    assert.equal(recordFacts.limits.records_per_frame,8);
    assert.equal(recordFacts.limits.publish_seconds,21600);
    await page.locator('details').filter({has:page.locator('#record-state')}).locator('summary').click();
    await page.waitForFunction(()=>document.querySelector('#record-state').textContent.startsWith('This computer'));
    await page.waitForFunction(() => !document.querySelector('#delivery-mode').disabled);
    await page.locator('#lighthouse-confirm').waitFor();
    await page.waitForFunction(()=>document.querySelector('#lighthouse-state').textContent==='Lighthouse role is off.');
    const roleConfig=await fs.readFile(session.config);
    assert.equal(await page.locator('#lighthouse-start').isDisabled(),true,'opening Network cannot grant exposure');
    await page.locator('#lighthouse-confirm').check();
    await page.locator('#lighthouse-confirm').focus();
    await page.waitForResponse(response=>response.url().endsWith('/_beacon/api/network/lighthouse')&&response.request().method()==='GET');
    assert.equal(await page.locator('#lighthouse-confirm').isChecked(),true);
    assert.equal(await page.locator('#lighthouse-confirm').evaluate(node=>node===document.activeElement),true,'role polling must preserve the consent draft and focus');
    await page.locator('#lighthouse-start').click();
    await page.waitForFunction(()=>document.querySelector('#lighthouse-state').textContent==='Sharing introductions with other networks.');
    const activeRole=cli('network','lighthouse','status');
    assert.equal(activeRole.enabled,true);assert.equal(activeRole.active,true);assert.equal(activeRole.connection_limit,512);assert.equal(activeRole.records.available,true);
    assert.deepEqual(activeRole.roles,['rendezvous']);
    assert.equal(await page.locator('#lighthouse-observation-confirm').isChecked(),false,'rendezvous cannot implicitly enable observation');
    assert.equal(await page.locator('#lighthouse-observation-start').isDisabled(),true);
    await page.locator('#lighthouse-observation-confirm').check();
    await page.locator('#lighthouse-observation-confirm').focus();
    await page.waitForResponse(response=>response.url().endsWith('/_beacon/api/network/lighthouse')&&response.request().method()==='GET');
    assert.equal(await page.locator('#lighthouse-observation-confirm').isChecked(),true);
    assert.equal(await page.locator('#lighthouse-observation-confirm').evaluate(node=>node===document.activeElement),true);
    await page.locator('#lighthouse-observation-start').click();
    await page.waitForFunction(()=>document.querySelector('#lighthouse-observation-state').textContent==='Checking addresses for introduced peers.'&&document.querySelector('#lighthouse-state').textContent==='Sharing introductions with other networks.');
    const bothRoles=cli('network','lighthouse','status');
    assert.deepEqual(bothRoles.roles,['observation','rendezvous']);
    assert.deepEqual(bothRoles.active_roles,['observation','rendezvous']);
    assert.equal(bothRoles.observation.state,'unknown','no introduced observer can create positive address evidence');
    for(const theme of ['dark','light']){
      await page.emulateMedia({colorScheme:theme});
      for(const language of ['en','bn']){
        if(await page.locator('html').getAttribute('lang')!==(language==='en'?'en':'bn-Latn'))await page.locator('#language-toggle').click();
        await page.waitForFunction(lang=>document.querySelector('#lighthouse-state').textContent===(lang==='en'?'Sharing introductions with other networks.':'Onno network-er shathe porichoy share hocche.'),language);
        assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,`${language}/${theme} lighthouse overflow`);
        await page.evaluate(await fs.readFile(process.env.BEACON_AXE,'utf8'));
        assert.deepEqual((await page.evaluate(async()=>(await axe.run(document,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations)).map(value=>value.id),[],`${language}/${theme} lighthouse accessibility`);
        await page.locator('#lighthouse-observation-stop').focus();
        await page.mouse.move(0,0);
        await page.waitForFunction(()=>{const link=document.querySelector('.skip-link');return !link||link.getBoundingClientRect().bottom<=0;});
        if(process.env.BEACON_SCREENSHOTS){
          await page.evaluate(()=>window.scrollTo(0,0));
          await page.screenshot({path:path.join(process.env.BEACON_SCREENSHOTS,`lighthouse-${language}-${theme}.png`),fullPage:true,animations:'disabled'});
        }
      }
    }
    if(await page.locator('html').getAttribute('lang')!=='en')await page.locator('#language-toggle').click();
    await page.waitForFunction(()=>document.querySelector('#lighthouse-title').textContent==='Be a lighthouse');
    await page.locator('#lighthouse-observation-stop').click();
    await page.waitForFunction(()=>document.querySelector('#lighthouse-observation-state').textContent==='Address-check service is off.'&&document.querySelector('#lighthouse-state').textContent==='Sharing introductions with other networks.');
    const oneRole=cli('network','lighthouse','status');
    assert.deepEqual(oneRole.roles,['rendezvous']);assert.equal(oneRole.connection_limit,512);
    await page.locator('#lighthouse-stop').click();
    await page.waitForFunction(()=>document.querySelector('#lighthouse-state').textContent==='Lighthouse role is off.'&&!document.querySelector('#lighthouse-form').hidden);
    assert.equal(cli('network','lighthouse','status').connection_limit,32);
    assert.equal(await page.locator('#lighthouse-confirm').isChecked(),false);
    assert.equal(await page.locator('#lighthouse-start').isDisabled(),true);
    assert.deepEqual(await fs.readFile(session.config),roleConfig,'session permission must not be written to saved config');
    const guest=await browser.newContext(),guestPage=await guest.newPage(),guestRoleRequests=[];
    guestPage.on('request',request=>{if(new URL(request.url()).pathname.startsWith('/_beacon/api/network/lighthouse'))guestRoleRequests.push(request.url());});
    await guestPage.goto(session.url+'/#network');
    await guestPage.waitForFunction(()=>document.querySelector('#lighthouse-state')?.textContent.includes('launcher'));
    assert.equal(await guestPage.locator('#lighthouse-form').isVisible(),false);
    assert.deepEqual(guestRoleRequests,[],'guest view fetched private role state');
    for(const method of ['get','head'])assert.equal((await guestPage.request[method](session.url+'/_beacon/api/network/lighthouse')).status(),403);
    await guest.close();
    let messageSent = false;
    for (const theme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: theme });
      for (const language of ['en', 'bn']) {
        if (await page.locator('html').getAttribute('lang') !== (language === 'bn' ? 'bn-Latn' : 'en')) await page.locator('#language-toggle').click();
        await page.waitForFunction(lang => document.querySelector('#paths-body label').textContent === (lang === 'en' ? 'Delivery setting' : 'Pouchhanor setting'), language);
        const select = page.locator('#delivery-mode');
        await select.selectOption('internet');
        await select.focus();
        const nextPoll = page.waitForResponse(response => response.url().endsWith('/_beacon/api/network/paths') && response.request().method() === 'GET');
        await nextPoll;
        assert.equal(await select.evaluate(node => node === document.activeElement), true, 'polling must retain keyboard focus');
        assert.equal(await select.inputValue(), 'internet', 'polling must preserve the draft choice');
        await page.locator('#paths-body button[type=submit]').click();
        const blocked = await waitMode('internet', false);
        assert.equal(blocked.lan.allowed, false);
        assert.equal(blocked.internet.supported, true);
        assert.equal(blocked.dialing.available,true);
        const command = cli('network', 'paths');
        assert.equal(command.policy.mode, 'internet');
        assert.equal(command.lan.running, false);
        if (!messageSent) {
          const message = cli('messages', 'send', '--to', session.recipient, '--body', 'Queued with Internet only and no introduced route');
          assert.equal(message.status, 'queued');
          assert.equal(message.path, '');
          messageSent = true;
        }
        const saved = cli('network', 'paths', '--mode', 'beacon');
        assert.deepEqual(saved, { requested_mode: 'beacon', saved: true });
        await waitMode('beacon', true);
        await page.waitForFunction(() => document.querySelector('#delivery-mode').value === 'beacon' && !document.querySelector('#delivery-mode').disabled);
        assert.equal(await page.evaluate(() => innerWidth === 320 && document.documentElement.scrollWidth <= innerWidth), true, `${language}/${theme} overflow`);
        await page.evaluate(await fs.readFile(process.env.BEACON_AXE, 'utf8'));
        const violations = await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa'] } })).violations);
        assert.deepEqual(violations.map(item => item.id), [], `${language}/${theme} Network accessibility`);
        if (process.env.BEACON_SCREENSHOTS) await page.screenshot({ path: path.join(process.env.BEACON_SCREENSHOTS, `network-${language}-${theme}.png`), fullPage: true });
      }
    }
    await fs.writeFile(path.join(directory, 'cautious'), 'enable');
    await page.waitForFunction(() => document.querySelector('#delivery-mode').disabled && document.querySelector('#paths-body').textContent.includes('Sabdhani'));
    const cautious = cli('network', 'paths');
    assert.equal(cautious.policy.cautious, true);
    assert.equal(cautious.policy.mailbox_only, true);
    assert.equal(cautious.lan.allowed, false);
    const status = await (await page.request.get(`${session.url}/_beacon/api/status`)).json();
    const refused = await page.request.post(`${session.url}/_beacon/api/network/paths`, { headers: { Origin: session.url, 'X-Beacon-CSRF': status.csrf_token, 'X-Beacon-Operator': session.token }, data: { mode: 'internet' } });
    assert.equal(refused.status(), 409);
    assert.equal(cli('network', 'paths').policy.mode, 'beacon');
    assert.equal(scripts.filter(name => name === '/_beacon/network.js').length, 1);
    assert.equal(scripts.includes('/_beacon/chat.js'), false);
    assert.equal(scripts.includes('/_beacon/sites.js'), false);
    for (const request of requests) {
      const url = new URL(request.url());
      assert.equal(url.origin, session.url, 'Network view must make no outside requests');
      if (!url.pathname.startsWith('/_beacon/api/')) assert.equal(request.headers()['x-beacon-operator'], undefined);
    }
    assert.deepEqual(errors, []);
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    assert.equal(await done, 0, output);
    await page.waitForFunction(() => document.querySelector('#paths-state').textContent.includes('Delivery pother obostha'));
    assert.equal(await page.locator('#paths-body div').isVisible(), false, 'an outage must hide previous live path facts');
    console.log('PASS actual serve/CLI Network: separate rendezvous/observation consent and withdrawal with 512/32 ownership, private guest boundary, eight language/theme axe scans, 320px, lazy loading, draft/focus, unchanged role config, mode reload, LAN blocked with Internet host retained, queued message, cautious guard and real outage');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    const code = await done;
    assert.equal(path.dirname(directory), path.resolve(os.tmpdir()));
    assert.ok(path.basename(directory).startsWith('beacon-network-browser-'));
    await fs.rm(directory, { recursive: true, force: true });
    assert.equal(code, 0, output);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
