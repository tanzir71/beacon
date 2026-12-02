// One real two-app mailbox delivery and narrow message display smoke.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { createECDH } = require('node:crypto');
const { spawn, execFileSync } = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds));

(async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-mailbox-delivery-'));
  let browser, output = '', exited = false;
  const child = spawn(process.env.BEACON_DELIVERY_TEST_BINARY, ['-test.run=^TestContactsBrowserApplicationFixture$', '-test.v'], {
    env: { ...process.env, BEACON_CONTACTS_BROWSER_DIRECTORY: directory }, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe']
  });
  child.stdout.on('data', data => { output += data; }); child.stderr.on('data', data => { output += data; });
  const done = new Promise((resolve, reject) => {
    child.on('error', reject); child.on('exit', code => { exited = true; resolve(code); });
  });
  try {
    let session;
    const startupDeadline = Date.now() + 25000;
    while (!session) {
      assert.equal(exited, false, output); assert.ok(Date.now() < startupDeadline, 'startup timed out');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(25); }
    }
    const cli = (app, ...args) => JSON.parse(execFileSync(process.env.BEACON_DELIVERY_COMMAND_BINARY, ['--lang', 'en', ...args, '--state', app.State], { encoding: 'utf8', windowsHide: true, timeout: 15000 }));
    const before = await fs.readFile(session.b.Config);
    const mailbox = cli(session.b, 'people', 'identity').public_key;
    cli(session.b, 'network', 'lighthouse', 'start', '--role', 'mailbox', '--confirm', 'mailbox');
    const readyDeadline = Date.now() + 10000;
    while (!cli(session.b, 'network', 'lighthouse', 'status').active_roles?.includes('mailbox')) {
      assert.ok(Date.now() < readyDeadline, 'mailbox not installed and published'); await delay(40);
    }
    const invitation = cli(session.b, 'people', 'invite');
    cli(session.a, 'people', 'accept', '--invite', invitation.text, '--name', 'Mailbox fixture');
    while (!cli(session.a, 'people', 'list').people.some(person => person.id === mailbox && person.reachable)) {
      assert.ok(Date.now() < readyDeadline, 'introduced mailbox not connected'); await delay(40);
    }
    const offlineIdentity = createECDH('secp256k1'); offlineIdentity.generateKeys();
    const recipient = offlineIdentity.getPublicKey(undefined, 'compressed').subarray(1).toString('hex');
    const sent = cli(session.a, 'messages', 'send', '--to', recipient, '--body', 'Encrypted copy held for an offline recipient');
    let retained;
    const deliveryDeadline = Date.now() + 10000;
    while (!retained) {
      const value = cli(session.a, 'messages', 'list', '--peer', recipient).messages.find(message => message.id === sent.id);
      if (value?.status === 'in_mailbox') { retained = value; break; }
      assert.ok(Date.now() < deliveryDeadline, 'no qualified mailbox commitment: ' + JSON.stringify(value)); await delay(40);
    }
    assert.equal(retained.mailbox, mailbox); assert.equal(retained.path, 'beacon');
    assert.ok(retained.mailbox_expires_at > Date.now() / 1000);
    assert.equal(retained.confirmed_at, undefined); assert.equal(retained.first_path, undefined);
    assert.ok(!retained.receipts?.length, 'mailbox storage invented a recipient receipt');
    assert.equal(retained.paths.find(value => value.kind === 'beacon-mailbox').outcomes.accepted, 1);
    browser = await chromium.launch({ headless: true });
    const context = await browser.newContext({ viewport: { width: 320, height: 900 }, isMobile: true, colorScheme: 'dark' });
    const page = await context.newPage(); page.setDefaultTimeout(10000);
    const errors = []; page.on('pageerror', error => errors.push(String(error)));
    await page.goto(`${session.a.URL}/?lang=en#operator=${session.a.Token}`);
    await page.locator('nav a[href="#messages"]').click(); await page.locator('#message-peer').fill(recipient);
    await page.locator('#conversation-form').evaluate(form => form.requestSubmit());
    const row = page.locator('#message-list article').filter({ hasText: sent.body });
    await row.locator('.message-mailbox').filter({ hasText: mailbox }).waitFor();
    assert.ok((await row.innerText()).includes('In mailbox'));
    assert.ok((await row.innerText()).includes('Recipient arrival is still unconfirmed.'));
    assert.ok(!(await row.innerText()).includes('✓'));
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, '320px overflow');
    if (process.env.BEACON_MAILBOX_DELIVERY_SCREENSHOT) await page.screenshot({ path: process.env.BEACON_MAILBOX_DELIVERY_SCREENSHOT, fullPage: true });
    assert.deepEqual(errors, []);
    assert.deepEqual(await fs.readFile(session.b.Config), before, 'session role changed saved configuration');
    console.log('PASS real mailbox delivery smoke: native introduced target, signed retention, private CLI, offline recipient unconfirmed, 320px message view, unchanged config');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    const code = await done;
    assert.equal(path.dirname(path.resolve(directory)), path.resolve(os.tmpdir()));
    assert.ok(path.basename(directory).startsWith('beacon-mailbox-delivery-'));
    await fs.rm(directory, { recursive: true, force: true });
    assert.equal(code, 0, output);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
