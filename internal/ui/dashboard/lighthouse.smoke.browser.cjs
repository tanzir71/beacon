// One real consent/start/stop flow. No accessibility, theme or language matrix.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds));

(async () => {
  assert.ok(process.env.BEACON_NETWORK_BROWSER_TEST_BINARY, 'set the command test binary');
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-relay-smoke-'));
  let output = '', browser, exited = false;
  const child = spawn(process.env.BEACON_NETWORK_BROWSER_TEST_BINARY, ['-test.run=^TestNetworkBrowserApplicationFixture$', '-test.v'], {
    env: { ...process.env, BEACON_NETWORK_BROWSER_DIRECTORY: directory }, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe']
  });
  child.stdout.on('data', data => { output += data; });
  child.stderr.on('data', data => { output += data; });
  const done = new Promise((resolve, reject) => {
    child.on('error', reject);
    child.on('exit', code => { exited = true; resolve(code); });
  });
  try {
    let session;
    const deadline = Date.now() + 15000;
    while (!session) {
      assert.equal(exited, false, output);
      assert.ok(Date.now() < deadline, 'application startup timed out');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(25); }
    }
    const before = await fs.readFile(session.config);
    browser = await chromium.launch({ headless: true });
    const page = await browser.newPage({ viewport: { width: 320, height: 900 }, colorScheme: 'dark' });
    page.setDefaultTimeout(10000);
    const errors = [];
    page.on('pageerror', error => errors.push(String(error)));
    await page.goto(`${session.url}/?lang=en#operator=${session.token}`);
    await page.locator('nav a[href="#network"]').click();
    const checkbox = page.locator('#lighthouse-relay-confirm'), start = page.locator('#lighthouse-relay-start');
    await checkbox.waitFor();
    assert.equal(await checkbox.isChecked(), false);
    assert.equal(await start.isDisabled(), true);
    await checkbox.check();
    await start.click();
    await page.waitForFunction(() => document.querySelector('#lighthouse-relay-state').textContent === 'Ready to forward encrypted peer connections.');
    const status = await page.evaluate(async () => (await apiFetch('/_beacon/api/network/lighthouse', { cache: 'no-store' })).json());
    assert.deepEqual(status.roles, ['relay']);
    assert.deepEqual(status.active_roles, ['relay']);
    assert.equal(status.relay.available, true);
    assert.equal(status.connection_limit, 512);
    assert.match(await page.locator('#lighthouse-relay-limits').textContent(), /120 seconds and 128 KiB/);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
    if (process.env.BEACON_SCREENSHOT) {
      await page.evaluate(() => window.scrollTo(0, 0));
      await page.screenshot({ path: process.env.BEACON_SCREENSHOT, fullPage: true });
    }
    await page.locator('#lighthouse-relay-stop').click();
    await page.waitForFunction(() => document.querySelector('#lighthouse-relay-state').textContent === 'Connection forwarding is off.');
    await page.waitForFunction(async () => {
      const status = await (await apiFetch('/_beacon/api/network/lighthouse', { cache: 'no-store' })).json();
      return !status.enabled && status.connection_limit === 32 && !status.relay.available;
    });
    assert.deepEqual(await fs.readFile(session.config), before, 'session consent changed saved configuration');
    assert.deepEqual(errors, []);
    console.log('PASS relay UI smoke: fresh consent, actual service, declared limits, 320px, stop/32-slot restoration, unchanged config');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    const code = await done;
    assert.equal(path.dirname(path.resolve(directory)), path.resolve(os.tmpdir()));
    assert.ok(path.basename(directory).startsWith('beacon-relay-smoke-'));
    await fs.rm(directory, { recursive: true, force: true });
    assert.equal(code, 0, output);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
