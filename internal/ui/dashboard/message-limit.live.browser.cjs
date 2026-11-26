// Real two-app UTF-8 input bounds, encrypted queue insertion and LAN receipt.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-message-limit-'));
  let browser, output = '', exited = false;
  const child = spawn(process.env.BEACON_DELIVERY_TEST_BINARY,
    ['-test.run=^TestContactsBrowserApplicationFixture$', '-test.v'], {
      env: {...process.env, BEACON_CONTACTS_BROWSER_DIRECTORY: directory},
      windowsHide: true, stdio: ['ignore', 'pipe', 'pipe']
    });
  child.stdout.on('data', data => { output += data; });
  child.stderr.on('data', data => { output += data; });
  const done = new Promise((resolve, reject) => {
    child.on('error', reject);
    child.on('exit', code => { exited = true; resolve(code); });
  });
  try {
    let session;
    const deadline = Date.now() + 25000;
    while (!session) {
      assert.equal(exited, false, output);
      assert.ok(Date.now() < deadline, 'real app fixture did not start');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    const command = (app, ...args) => execFileSync(process.env.BEACON_DELIVERY_COMMAND_BINARY,
      ['--lang', 'en', ...args, '--state', app.State], {encoding: 'utf8', windowsHide: true, timeout: 15000});
    const cli = (app, ...args) => JSON.parse(command(app, ...args));
    const a = cli(session.a, 'people', 'identity'), b = cli(session.b, 'people', 'identity');
    const invitation = cli(session.b, 'people', 'invite');
    cli(session.a, 'people', 'accept', '--invite', invitation.text, '--name', 'Message limit fixture');
    const readyUntil = Date.now() + 10000;
    while (!cli(session.a, 'people', 'list').people.some(person => person.id === b.public_key && person.reachable)) {
      assert.ok(Date.now() < readyUntil, 'signed introduction did not authenticate'); await delay(40);
    }
    browser = await chromium.launch({headless: true});
    const context = await browser.newContext({viewport: {width: 320, height: 900}, isMobile: true});
    await context.addInitScript({path: process.env.BEACON_AXE});
    const page = await context.newPage(); page.setDefaultTimeout(10000);
    const requests = [], errors = [];
    page.on('request', request => requests.push(request));
    page.on('pageerror', error => errors.push(String(error)));
    await page.goto(`${session.a.URL}/?lang=en#operator=${session.a.Token}`);
    await page.locator('nav a[href="#home"][aria-current]').waitFor();
    assert.equal(requests.some(request => new URL(request.url()).pathname.endsWith('/chat.js')), false);
    await page.locator('nav a[href="#messages"]').click();
    await page.locator('#message-peer').fill(b.public_key);
    await page.locator('#conversation-form').evaluate(form => form.requestSubmit());
    await page.locator('#message-compose').waitFor();
    assert.equal(await page.locator('#message-body').getAttribute('maxlength'), '4096');
    const posts = () => requests.filter(request => request.method() === 'POST' && new URL(request.url()).pathname === '/_beacon/api/messages').length;
    const overflow = '😀'.repeat(1024) + 'a'; // 2049 UTF-16 units, 4097 UTF-8 bytes.
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({colorScheme: theme});
      for (const language of ['en', 'bn']) {
        if (await page.locator('html').getAttribute('lang') !== (language === 'en' ? 'en' : 'bn-Latn')) await page.locator('#language-toggle').click();
        await page.locator('#message-body').fill(overflow);
        const before = posts();
        await page.locator('#message-compose').evaluate(form => form.requestSubmit());
        assert.equal(await page.locator('#send-state').innerText(), language === 'en' ? 'Message body exceeds 4096 UTF-8 bytes.' : 'Message 4096 UTF-8 byte-er cheye boro.');
        assert.ok((await page.locator('#send-state').innerText()).includes('4096'));
        assert.equal(posts(), before, 'oversized UTF-8 draft reached the API');
        assert.equal(await page.locator('#message-body').inputValue(), overflow, 'rejection changed the draft');
        assert.equal(await page.locator('#message-send').isEnabled(), true);
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
        const violations = await page.evaluate(async () => (await axe.run(document, {runOnly: {type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']}})).violations);
        assert.deepEqual(violations, []);
        if (process.env.BEACON_SCREENSHOTS) await page.screenshot({path: path.join(process.env.BEACON_SCREENSHOTS, `message-limit-${language}-${theme}.png`), fullPage: true});
      }
    }
    const operator = {'X-Beacon-Operator': session.a.Token};
    const status = await context.request.get(`${session.a.URL}/_beacon/api/status`, {headers: operator});
    assert.equal(status.status(), 200);
    const csrf = (await status.json()).csrf_token;
    for (const body of ['x'.repeat(4097), '€'.repeat(1365) + 'ab', overflow]) {
      const response = await context.request.post(`${session.a.URL}/_beacon/api/messages`, {
        headers: {...operator, 'X-Beacon-CSRF': csrf, Origin: new URL(session.a.URL).origin},
        data: {recipient: b.public_key, body}
      });
      assert.equal(response.status(), 413, await response.text());
    }
    const sent = [];
    for (const body of ['x'.repeat(4096), '€'.repeat(1365) + 'a', '😀'.repeat(1024)]) {
      await page.locator('#message-body').fill(body);
      const [response] = await Promise.all([
        page.waitForResponse(response => response.request().method() === 'POST' && new URL(response.url()).pathname === '/_beacon/api/messages'),
        page.locator('#message-send').click()
      ]);
      assert.equal(response.status(), 202);
      const message = await response.json();
      assert.equal(message.body, body); assert.equal(message.status, 'queued'); sent.push(message);
      await page.waitForFunction(() => document.querySelector('#message-body').value === '');
      await page.waitForFunction(body => [...document.querySelectorAll('.message-body')].some(node => node.textContent === body), body);
    }
    // HTML escaping expands this legal body to >24 KiB in the CLI's JSON request.
    const escaped = '<'.repeat(4096);
    sent.push(cli(session.a, 'messages', 'send', '--to', b.public_key, '--body', escaped));
    for (const body of ['x'.repeat(4097), '€'.repeat(1365) + 'ab', overflow]) {
      assert.throws(() => command(session.a, 'messages', 'send', '--to', b.public_key, '--body', body), error => error.status === 2 && error.stdout === '' && error.stderr.includes('4096'));
    }
    const deliveredUntil = Date.now() + 10000;
    while (true) {
      const outgoing = cli(session.a, 'messages', 'list', '--peer', b.public_key).messages;
      const incoming = cli(session.b, 'messages', 'list', '--peer', a.public_key).messages;
      if (outgoing.length === 4 && incoming.length === 4 && sent.every(message => outgoing.some(item => item.id === message.id && item.body === message.body && item.status === 'delivered') && incoming.some(item => item.id === message.id && item.body === message.body))) break;
      assert.ok(Date.now() < deliveredUntil, 'accepted boundary text did not reach the recipient exactly once'); await delay(40);
    }
    for (const request of requests) assert.equal(new URL(request.url()).origin, new URL(session.a.URL).origin);
    assert.deepEqual(errors, []);
    console.log('PASS real browser/API/CLI/Events 4096-byte ASCII/three-byte/four-byte/HTML-escaped bodies, pre-request overflow rejection, retained drafts, lazy chat, encrypted LAN delivery once, both languages/themes, 320px and axe AA');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    assert.equal(await done, 0, output);
    assert.equal(path.dirname(directory), path.resolve(os.tmpdir()));
    assert.ok(path.basename(directory).startsWith('beacon-message-limit-'));
    await fs.rm(directory, {recursive: true, force: true});
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
