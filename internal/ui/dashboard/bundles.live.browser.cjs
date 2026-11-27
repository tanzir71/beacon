// A real browser export reaches the real root/Events owners and is imported by
// the actual CLI. Controlled responses below qualify UI protocol states only.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-bundles-browser-'));
  let output = '', browser, exited = false;
  const child = spawn(process.env.BEACON_BUNDLE_BROWSER_TEST_BINARY, ['-test.run=^TestContactsBrowserApplicationFixture$', '-test.v'], {
    env: {...process.env, BEACON_CONTACTS_BROWSER_DIRECTORY: directory}, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
  });
  child.stdout.on('data', data => { output += data; }); child.stderr.on('data', data => { output += data; });
  const done = new Promise((resolve, reject) => { child.on('error', reject); child.on('exit', code => { exited = true; resolve(code); }); });
  try {
    let session; const deadline = Date.now() + 25000;
    while (!session) {
      assert.equal(exited, false, output); assert.ok(Date.now() < deadline, 'fixture startup');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    const cli = (app, input, ...args) => JSON.parse(execFileSync(process.env.BEACON_BUNDLE_COMMAND_BINARY, ['--lang', 'en', ...args, '--state', app.State], {encoding: 'utf8', input, windowsHide: true, timeout: 60000}));
    const read = async (app, route) => {
      const response = await fetch(app.URL + route, {headers: {'X-Beacon-Operator': app.Token, 'Accept-Language': 'en'}});
      assert.equal(response.status, 200, await response.clone().text()); return response.json();
    };
    for (const app of [session.a, session.b]) cli(app, '', 'network', 'paths', '--mode', 'internet');
    const ready = Date.now() + 10000;
    for (;;) {
      const facts = await read(session.a, '/_beacon/api/network/paths');
      if (facts.policy.mode === 'internet' && !facts.lan.running) break;
      assert.ok(Date.now() < ready, 'LAN did not stop'); await delay(30);
    }
    const sender = cli(session.a, '', 'people', 'identity'), recipient = cli(session.b, '', 'people', 'identity');
    const body = 'browser offline export carries this genuine queued message';
    const nonce = (await read(session.a, '/_beacon/api/status')).csrf_token;
    const queued = await fetch(session.a.URL + '/_beacon/api/messages', {method: 'POST', headers: {'Content-Type': 'application/json', 'X-Beacon-Operator': session.a.Token, 'X-Beacon-CSRF': nonce, Origin: session.a.URL}, body: JSON.stringify({recipient: recipient.public_key, body})});
    assert.equal(queued.status, 202, await queued.text());
    browser = await chromium.launch({headless: true});
    const context = await browser.newContext({viewport: {width: 320, height: 900}, isMobile: true, acceptDownloads: true});
    await context.addInitScript({path: process.env.BEACON_AXE});
    const page = await context.newPage(); page.setDefaultTimeout(10000);
    const requests = [], errors = [], downloads = [];
    page.on('request', request => requests.push(request)); page.on('pageerror', error => errors.push(String(error))); page.on('download', download => downloads.push(download));
    await page.goto(`${session.a.URL}/?lang=en#operator=${session.a.Token}`);
    await page.locator('nav a[href="#home"][aria-current]').waitFor();
    assert.equal(requests.some(request => new URL(request.url()).pathname.includes('/bundle')), false, 'Home loaded offline controls or private reads');
    await page.locator('nav a[href="#network"]').click();
    await page.locator('#bundle-export:enabled').waitFor();
    await page.locator('#bundle-export').click();
    await page.waitForFunction(() => document.querySelector('#bundle-state').textContent.includes('Select queued'));
    assert.equal(requests.filter(request => new URL(request.url()).pathname.endsWith('/bundle/export')).length, 0);
    await page.locator('#bundle-messages').check(); await page.locator('#bundle-address-book').check();
    await page.locator('#bundle-passphrase').fill('short'); await page.locator('#bundle-export').click();
    await page.waitForFunction(() => document.querySelector('#bundle-state').textContent.includes('valid passphrase'));
    assert.equal(requests.filter(request => new URL(request.url()).pathname.endsWith('/bundle/export')).length, 0);
    const phrase = '  public browser offline passphrase  ';
    await page.locator('#bundle-passphrase').fill(phrase);
    const admission = page.waitForResponse(response => new URL(response.url()).pathname === '/_beacon/api/bundle/export' && response.request().method() === 'POST');
    await page.locator('#bundle-export').click(); const accepted = await admission;
    assert.equal(accepted.status(), 202); const admitted = await accepted.json();
    assert.match(admitted.id, /^[a-f0-9]{32}$/);
    assert.deepEqual(accepted.request().postDataJSON(), {messages: true, address_book: true, passphrase: phrase});
    assert.ok((await accepted.request().allHeaders())['x-beacon-csrf']);
    await page.waitForFunction(() => document.querySelector('#bundle-passphrase').value === '');
    await page.reload();
    await page.locator('#bundle-download').waitFor({state: 'visible', timeout: 60000});
    assert.equal((await read(session.a, '/_beacon/api/bundle/jobs/current')).id, admitted.id, 'refresh lost the root job');
    const before = await read(session.a, '/_beacon/api/messages?peer=' + recipient.public_key);
    assert.equal(before.messages[0].status, 'queued');
    const incoming = page.waitForEvent('download'); await page.locator('#bundle-download').click(); const transfer = await incoming;
    const archive = path.join(directory, 'browser.age'); await transfer.saveAs(archive);
    const wire = await fs.readFile(archive);
    assert.ok(wire.subarray(0, 22).toString().startsWith('age-encryption.org/v1\n')); assert.equal(wire.includes(Buffer.from(body)), false);
    assert.equal((await read(session.a, '/_beacon/api/messages?peer=' + recipient.public_key)).messages[0].status, 'queued', 'download fabricated delivery');
    const imported = cli(session.b, phrase, 'bundle', 'import', archive, '--passphrase-stdin');
    assert.equal(imported.state, 'completed'); assert.equal(imported.result.events.processed, 1);
    const arrived = await read(session.b, '/_beacon/api/messages?peer=' + sender.public_key);
    assert.equal(arrived.messages.length, 1); assert.equal(arrived.messages[0].body, body);
    assert.equal((await read(session.a, '/_beacon/api/messages?peer=' + recipient.public_key)).messages[0].status, 'queued', 'recipient import without a returned receipt fabricated sender confirmation');
    assert.deepEqual(await fs.readFile(archive), wire, 'import changed the downloaded file');
    assert.equal(await page.evaluate(phrase => Object.values(localStorage).some(value => value.includes(phrase)) || Object.values(sessionStorage).some(value => value.includes(phrase)), phrase), false);

    // Controlled protocol facts: accepted cancellation remains canceling until
    // joined, and inconsistent chunk totals cannot produce a download.
    const facts = await read(session.a, '/_beacon/api/bundle'); facts.max_chunk_bytes = 4; facts.has_job = true;
    const fake = {id: 'a'.repeat(32), operation: 'export', state: 'running', phase: 'preparing', result: {bytes: 0}};
    await page.route('**/_beacon/api/bundle', route => route.fulfill({json: facts}));
    await page.route('**/_beacon/api/bundle/jobs/current', route => route.fulfill({json: fake}));
    let canceled = false;
    await page.route('**/_beacon/api/bundle/cancel', async route => { assert.deepEqual(route.request().postDataJSON(), {id: fake.id}); assert.ok((await route.request().allHeaders())['x-beacon-csrf']); canceled = true; fake.state = 'canceling'; await route.fulfill({status: 202, json: {id: fake.id}}); });
    await page.locator('#bundle-cancel').waitFor({state: 'visible'}); await page.locator('#bundle-cancel').click();
    await page.waitForFunction(() => document.querySelector('#bundle-state').textContent.includes('still stopping'));
    assert.equal(canceled, true); assert.equal(await page.locator('#bundle-export').isDisabled(), true); assert.equal(await page.locator('#bundle-cancel').isDisabled(), true);
    fake.state = 'canceled'; await page.waitForFunction(() => document.querySelector('#bundle-state').textContent.includes('operation canceled'));
    assert.equal(await page.locator('#bundle-export').isDisabled(), false);
    fake.state = 'completed'; fake.result.bytes = 8;
    await page.locator('#bundle-download').waitFor({state: 'visible'});
    let bad = true; const ranges = [];
    const chunkRoute = url => url.pathname.startsWith('/_beacon/api/bundle/jobs/') && url.pathname.endsWith('/chunk');
    await page.route(chunkRoute, route => { const url = new URL(route.request().url()), offset = Number(url.searchParams.get('offset')), size = Number(url.searchParams.get('size')); ranges.push([offset, size]); assert.equal(size, 4); return route.fulfill({json: {total: bad ? 9 : 8, data: Buffer.from(offset === 0 ? 'abcd' : 'efgh').toString('base64')}}); });
    const previousDownloads = downloads.length; await page.locator('#bundle-download').click();
    await page.waitForFunction(() => document.querySelector('#bundle-state').textContent.includes('did not finish'));
    assert.equal(downloads.length, previousDownloads, 'inconsistent chunks produced a file');
    const englishDetail = await page.locator('#bundle-detail').innerText(); assert.ok(englishDetail);
    await page.evaluate(() => changeLanguage('bn'));
    await page.waitForFunction(() => document.querySelector('#bundles-title').textContent === 'Offline file');
    assert.notEqual(await page.locator('#bundle-detail').innerText(), englishDetail, 'a language change retained an English operation diagnostic');
    await page.evaluate(() => changeLanguage('en'));
    await page.waitForFunction(() => document.querySelector('#bundles-title').textContent === 'Offline files');
    bad = false; ranges.length = 0;
    const protocolDownload = page.waitForEvent('download'); await page.locator('#bundle-download').click();
    await (await protocolDownload).saveAs(path.join(directory, 'protocol-only.bin'));
    assert.equal((await fs.readFile(path.join(directory, 'protocol-only.bin'))).toString(), 'abcdefgh');
    assert.deepEqual(ranges, [[0, 4], [4, 4]]);
    await page.unrouteAll({behavior: 'wait'}); await page.reload(); await page.locator('#bundle-download').waitFor({state: 'visible'});
    for (const language of ['en', 'bn']) for (const theme of ['dark', 'light']) {
      await page.locator('#bundle-passphrase').fill('public focus preservation fixture'); await page.locator('#bundle-passphrase').focus();
      await page.evaluate(async ({language, theme}) => { await changeLanguage(language); document.documentElement.dataset.beaconTheme = theme; }, {language, theme});
      await page.waitForFunction(language => document.querySelector('#bundles-title').textContent === (language === 'en' ? 'Offline files' : 'Offline file'), language);
      assert.equal(await page.locator('#bundle-passphrase').inputValue(), 'public focus preservation fixture');
      assert.equal(await page.evaluate(() => document.activeElement.id), 'bundle-passphrase');
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, `${language}/${theme} overflow`);
      const scan = await page.evaluate(async () => axe.run(document.querySelector('#network-bundles'), {runOnly: {type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']}}));
      assert.deepEqual(scan.violations.map(value => ({id: value.id, targets: value.nodes.map(node => node.target)})), [], `${language}/${theme} axe`);
      if (process.env.BEACON_SCREENSHOTS) { await fs.mkdir(process.env.BEACON_SCREENSHOTS, {recursive: true}); await page.locator('#network-bundles').screenshot({path: path.join(process.env.BEACON_SCREENSHOTS, `bundles-${language}-${theme}.png`)}); }
    }
    const guestContext = await browser.newContext(); const guest = await guestContext.newPage(); const guestReads = [];
    guest.on('request', request => { if (new URL(request.url()).pathname.startsWith('/_beacon/api/bundle')) guestReads.push(request.url()); });
    await guest.goto(session.a.URL + '/?lang=en#network');
    await guest.waitForFunction(() => document.querySelector('#bundle-state')?.textContent.includes('control link'));
    assert.equal(await guest.locator('#bundle-export').isVisible(), false); assert.deepEqual(guestReads, []);
    await guestContext.close(); assert.deepEqual(errors, []);
    console.log(JSON.stringify({actualEncryptedBytes: wire.length, actualRecipientMessages: arrived.messages.length, sourceStillQueued: true, refreshRecovery: true, controlledCancelAndChunkChecks: true, axeScans: 4}));
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    assert.equal(await done, 0, output);
    const base = await fs.realpath(os.tmpdir()), target = await fs.realpath(directory), relative = path.relative(base, target);
    assert.ok(relative && !relative.startsWith('..') && !path.isAbsolute(relative) && path.basename(target).startsWith('beacon-bundles-browser-'));
    await fs.rm(target, {recursive: true, force: true});
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
