// Real discovery/Beacon responses -> read-only reach API -> UI and built CLI.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { spawn, execFileSync } = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  assert.ok(process.env.BEACON_REACH_BROWSER_TEST_BINARY);
  assert.ok(process.env.BEACON_REACH_COMMAND_BINARY);
  assert.ok(process.env.BEACON_AXE);
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-reach-browser-'));
  let browser, output = '', exited = false;
  const child = spawn(process.env.BEACON_REACH_BROWSER_TEST_BINARY, ['-test.run=^TestReachBrowserApplicationFixture$', '-test.v'], {
    env: { ...process.env, BEACON_REACH_BROWSER_DIRECTORY: directory }, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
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
      assert.equal(exited, false, `reach fixture exited: ${output}`);
      assert.ok(Date.now() < deadline, 'reach fixture did not start');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    const cli = (state, ...args) => JSON.parse(execFileSync(process.env.BEACON_REACH_COMMAND_BINARY, ['network', ...args, '--state', state], { encoding: 'utf8', windowsHide: true, timeout: 15000 }));
    const wait = async predicate => {
      const limit = Date.now() + 10000;
      for (;;) {
        const data = cli(session.state, 'reach');
        if (predicate(data)) return data;
        assert.ok(Date.now() < limit, 'actual reach transition did not arrive');
        await delay(50);
      }
    };
    const connected = await wait(data => data.state === 'lan' && data.evidence.some(item => item.target === session.otherKey && item.answered));
    assert.equal(connected.coverage.lan, true);
    assert.equal(connected.coverage.internet, false);
    assert.equal(connected.coverage.lighthouses, false);
    browser = await chromium.launch({ headless: true });
    const context = await browser.newContext({ viewport: { width: 320, height: 900 }, isMobile: true, colorScheme: 'dark' });
    const page = await context.newPage();
    const errors = [], requests = [];
    page.on('pageerror', error => errors.push(String(error)));
    page.on('request', request => requests.push(request));
    await page.goto(`${session.url}/?lang=en#operator=${session.token}`);
    assert.equal(requests.some(request => request.url().endsWith('/_beacon/network.js')), false);
    await page.locator('nav a[href="#network"]').click();
    await page.waitForFunction(() => document.querySelector('#reach-state')?.textContent.includes('This network only'));
    for (const scheme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: scheme });
      for (const language of ['en', 'bn']) {
        if (await page.locator('html').getAttribute('lang') !== (language === 'en' ? 'en' : 'bn-Latn')) await page.locator('#language-toggle').click();
        await page.waitForFunction(lang => document.querySelector('#reach-state')?.textContent.includes(lang === 'en' ? 'This network only' : 'Shudhu ei network'), language);
        assert.equal(await page.locator('#reach-state .confirmed').count(), 1);
        await page.locator('#network-reach summary').click();
        await page.locator('#reach-evidence code').filter({ hasText: session.otherKey }).waitFor();
        assert.equal(await page.evaluate(() => innerWidth === 320 && document.documentElement.scrollWidth <= innerWidth), true);
        await page.evaluate(await fs.readFile(process.env.BEACON_AXE, 'utf8'));
        const violations = await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa'] } })).violations);
        assert.deepEqual(violations.map(item => item.id), [], `${language}/${scheme} reach accessibility`);
        if (process.env.BEACON_SCREENSHOTS) await page.screenshot({ path: path.join(process.env.BEACON_SCREENSHOTS, `reach-${language}-${scheme}.png`), fullPage: true });
        await page.locator('#network-reach summary').click();
      }
    }
    cli(session.otherState, 'paths', '--mode', 'internet');
    const withoutOther = await wait(data => !data.evidence.some(item => item.target === session.otherKey));
    assert.equal(withoutOther.state, withoutOther.evidence.some(item => item.answered) ? 'lan' : 'off_grid');
    // Monitoring disabled by policy must be unmeasured, not a fabricated outage.
    cli(session.state, 'paths', '--mode', 'internet');
    const unmeasured = await wait(data => data.state === 'unknown' && !data.coverage.lan);
    assert.deepEqual(unmeasured.evidence, []);
    await page.waitForFunction(() => document.querySelector('#reach-state').textContent.includes('Mapa hoyni'));
    assert.equal(await page.locator('#reach-state .confirmed').count(), 0);
    assert.equal(await page.locator('#network-reach details').isVisible(), false);
    for (const request of requests) {
      const url = new URL(request.url());
      assert.equal(url.origin, session.url, 'reach view must not make outside requests');
      if (!url.pathname.startsWith('/_beacon/api/')) assert.equal(request.headers()['x-beacon-operator'], undefined);
    }
    assert.deepEqual(errors, []);
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    assert.equal(await done, 0, output);
    await page.waitForFunction(() => document.querySelector('#network-reach').textContent.includes('Pouchhanor poridhi-r proman pawa jacche na'));
    assert.equal(await page.locator('#reach-state .confirmed').count(), 0);
    console.log('PASS real two-node reach API/UI/CLI: authenticated LAN evidence, target departure, policy-stopped monitoring, no outside requests, both languages/themes, 320px, axe AA, real server outage');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    const code = await done;
    assert.equal(path.dirname(directory), path.resolve(os.tmpdir()));
    assert.ok(path.basename(directory).startsWith('beacon-reach-browser-'));
    await fs.rm(directory, { recursive: true, force: true });
    assert.equal(code, 0, output);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
