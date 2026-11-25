// Real PIN gate: localized refusals -> signed cookie -> protected application.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  assert.ok(process.env.BEACON_PIN_BROWSER_TEST_BINARY, 'set the opt-in race-built PIN test binary');
  assert.ok(process.env.BEACON_AXE, 'set the local axe script');
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-pin-browser-'));
  let output = '', browser, exited = false;
  const child = spawn(process.env.BEACON_PIN_BROWSER_TEST_BINARY, ['-test.run=^TestPINBrowserFixture$', '-test.v'], {
    env: { ...process.env, BEACON_PIN_BROWSER_DIRECTORY: directory }, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
  });
  child.stdout.on('data', chunk => { output += chunk; });
  child.stderr.on('data', chunk => { output += chunk; });
  const done = new Promise((resolve, reject) => {
    child.on('error', reject);
    child.on('exit', code => { exited = true; resolve(code); });
  });
  try {
    let session;
    const deadline = Date.now() + 20000;
    while (!session) {
      assert.equal(exited, false, `PIN fixture exited: ${output}`);
      assert.ok(Date.now() < deadline, 'PIN fixture did not publish its URL');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    browser = await chromium.launch({ headless: true });
    const colors = new Set();
    for (const scheme of ['light', 'dark']) {
      for (const language of ['en', 'bn']) {
        const context = await browser.newContext({ viewport: { width: 320, height: 720 }, isMobile: true, colorScheme: scheme });
        const page = await context.newPage();
        const requests = [], errors = [];
        page.on('request', request => requests.push(request));
        page.on('pageerror', error => errors.push(String(error)));
        const target = `${session.url}/notes/?lang=${language}&raw=%25v&value=%7B0%7D`;
        const response = await page.goto(target);
        assert.equal(response.status(), 401);
        assert.equal(response.headers()['content-language'], language === 'bn' ? 'bn-Latn' : 'en');
        const check = async () => {
          assert.equal(await page.locator('html').getAttribute('lang'), language === 'bn' ? 'bn-Latn' : 'en');
          assert.equal(await page.locator('h1').innerText(), language === 'bn' ? 'Beacon unlock korun' : 'Unlock Beacon');
          assert.equal(await page.locator('script').count(), 0);
          assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth && innerWidth === 320), true);
          assert.equal(await page.locator('[name=return_to]').inputValue(), new URL(target).pathname + new URL(target).search);
          colors.add(await page.evaluate(() => getComputedStyle(document.body).backgroundColor));
          await page.evaluate(await fs.readFile(process.env.BEACON_AXE, 'utf8'));
          const violations = await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa'] } })).violations);
          assert.deepEqual(violations.map(item => item.id), [], `${language}/${scheme} PIN accessibility`);
        };
        await check();
        if (process.env.BEACON_SCREENSHOTS) await page.screenshot({ path: path.join(process.env.BEACON_SCREENSHOTS, `pin-${language}-${scheme}.png`), fullPage: true });
        await page.locator('#pin').fill('000000');
        const refused = page.waitForResponse(response => response.request().method() === 'POST');
        await page.getByRole('button').click();
        assert.equal((await refused).status(), 401);
        await page.waitForURL(`${session.url}/_beacon/login?lang=${language}`);
        assert.equal(await page.getByRole('alert').innerText(), language === 'bn' ? 'PIN meleni.' : 'That PIN did not match.');
        assert.deepEqual(await context.cookies(), []);
        await check();
        await page.locator('#pin').fill('123456');
        await page.getByRole('button').click();
        await page.waitForURL(target);
        assert.equal(await page.locator('body').innerText(), 'Unlocked app');
        const cookies = await context.cookies();
        assert.equal(cookies.length, 1);
        assert.equal(cookies[0].name, 'beacon_session');
        assert.equal(cookies[0].httpOnly, true);
        assert.equal(cookies[0].sameSite, 'Strict');
        assert.ok(cookies[0].expires > Date.now() / 1000 + 29 * 24 * 60 * 60);
        assert.deepEqual(errors, []);
        for (const request of requests) {
          assert.equal(new URL(request.url()).origin, session.url, 'PIN gate must make no outside requests');
          assert.equal(request.resourceType(), 'document', 'PIN gate must need no protected assets');
        }
        await context.close();
      }
    }
    assert.equal(colors.size, 2, 'PIN page must follow the system theme');
    console.log('PASS real PIN gate: both languages/themes, 320px, axe AA, localized wrong PIN, signed 30-day cookie, protected app, no asset/outside requests');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    const code = await done;
    assert.equal(path.dirname(directory), path.resolve(os.tmpdir()));
    assert.ok(path.basename(directory).startsWith('beacon-pin-browser-'));
    await fs.rm(directory, { recursive: true, force: true });
    assert.equal(code, 0, output);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
