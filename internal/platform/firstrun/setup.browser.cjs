// Real loopback setup -> identity/config/state -> localized dashboard proof.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  assert.ok(process.env.BEACON_SETUP_BROWSER_TEST_BINARY, 'set the opt-in race-built setup test binary');
  assert.ok(process.env.BEACON_AXE, 'set the local axe script');
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-setup-browser-'));
  let output = '', browser, exited = false, failure;
  const child = spawn(process.env.BEACON_SETUP_BROWSER_TEST_BINARY, ['-test.run=^TestSetupBrowserFixture$', '-test.v'], {
    env: { ...process.env, BEACON_SETUP_BROWSER_DIRECTORY: directory }, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
  });
  child.stdout.on('data', chunk => { output += chunk; });
  child.stderr.on('data', chunk => { output += chunk; });
  const done = new Promise((resolve, reject) => {
    child.on('error', reject);
    child.on('exit', code => { exited = true; resolve(code); });
  });
  const read = async name => {
    const deadline = Date.now() + 20000;
    for (;;) {
      assert.equal(exited, false, `setup fixture exited before ${name}: ${output}`);
      assert.ok(Date.now() < deadline, `setup fixture did not publish ${name}`);
      try { return JSON.parse(await fs.readFile(path.join(directory, `${name}.json`), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
  };
  try {
    const session = await read('session');
    browser = await chromium.launch({ headless: true });
    // No JavaScript is needed for setup, including either preference control.
    const context = await browser.newContext({ locale: 'bn-BD', viewport: { width: 320, height: 900 }, colorScheme: 'dark' });
    const page = await context.newPage();
    const errors = [], requests = [];
    page.on('pageerror', error => errors.push(String(error)));
    page.on('request', request => requests.push(request.url()));
    await page.goto(session.url);
    assert.equal(await page.locator('html').getAttribute('lang'), 'bn-Latn');
    const absent = async () => {
      for (const name of ['state', 'config', 'identity']) {
        await assert.rejects(fs.stat(session[name]), { code: 'ENOENT' }, `${name} must remain absent until Start`);
      }
    };
    const noScript = await browser.newContext({ javaScriptEnabled: false, locale: 'en-US' });
    const plain = await noScript.newPage();
    await plain.goto(session.url);
    await plain.getByRole('button', { name: 'Banglish', exact: true }).click();
    assert.equal(await plain.locator('html').getAttribute('lang'), 'bn-Latn');
    await noScript.close();
    await page.locator('#display-name').fill('রাফি <b>');
    const draftPath = path.join(directory, 'missing-site');
    await page.locator('#apps-root').fill(draftPath);
    await page.locator('[name=autostart]').check();
    await page.getByRole('button', { name: 'English', exact: true }).focus();
    await page.keyboard.press('Enter');
    await page.waitForURL('**/preferences?lang=en&theme=auto');
    assert.equal(await page.locator('#display-name').inputValue(), 'রাফি <b>');
    assert.equal(await page.locator('#apps-root').inputValue(), draftPath);
    assert.equal(await page.locator('[name=autostart]').isChecked(), true);
    assert.equal(await page.locator('#setup-fields b').count(), 0);
    for (const language of ['en', 'bn']) {
      await page.getByRole('button', { name: language === 'en' ? 'English' : 'Banglish', exact: true }).click();
      for (const theme of ['dark', 'light']) {
        await page.locator(`button[formaction*="theme=${theme}"]`).click();
        assert.equal(await page.locator('html').getAttribute('data-beacon-theme'), theme);
        await page.evaluate(() => document.fonts.ready);
        assert.equal(await page.evaluate(() => document.fonts.check('15px "Anek Latin"') && document.fonts.check('13px "JetBrains Mono"')), true);
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, `${language}/${theme} must fit 320px`);
        // DevTools evaluates the local audit library; product CSP keeps all
        // document scripts disabled, and setup itself has no scripts.
        await page.evaluate(await fs.readFile(process.env.BEACON_AXE, 'utf8'));
        const violations = await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'] } })).violations);
        assert.deepEqual(violations, [], `${language}/${theme} WCAG AA`);
        if (process.env.BEACON_SETUP_SCREENSHOTS) {
          await fs.mkdir(process.env.BEACON_SETUP_SCREENSHOTS, { recursive: true });
          await page.screenshot({ path: path.join(process.env.BEACON_SETUP_SCREENSHOTS, `setup-${language}-${theme}.png`), fullPage: true });
        }
        await absent();
        await assert.rejects(fs.stat(draftPath), { code: 'ENOENT' });
      }
    }
    assert.equal(new URL(page.url()).searchParams.has('display_name'), false);
    await page.locator('#display-name').fill(' ');
    await page.getByRole('button', { name: 'Beacon chalu korun', exact: true }).click();
    await page.getByRole('alert').waitFor();
    assert.match(await page.getByRole('alert').textContent(), /Nam 1 theke 64/);
    await absent();
    await page.locator('#display-name').fill('রাফি <b>');
    await page.locator('#apps-root').fill('');
    await page.locator('[name=autostart]').uncheck();
    await page.getByRole('button', { name: 'Beacon chalu korun', exact: true }).click();
    await page.getByRole('heading', { name: 'Beacon chalu hocche', exact: true }).waitFor();
    const completed = await read('completed');
    for (const name of ['state', 'config', 'identity']) assert.equal((await fs.stat(session[name])).isFile(), true);
    const home = await context.newPage();
    await home.goto(completed.url);
    await home.locator('#home-sites[aria-busy="false"]').waitFor();
    assert.equal(await home.locator('html').getAttribute('lang'), 'bn-Latn');
    assert.equal(await home.locator('html').getAttribute('data-beacon-theme'), 'light');
    assert.equal(await home.locator('#page-title').textContent(), 'Ekhon ja pawa jay');
    await home.evaluate(() => localStorage.setItem('beacon.lang', 'en'));
    await home.goto(completed.url);
    await home.waitForFunction(() => document.documentElement.lang === 'en');
    assert.equal(await home.locator('#page-title').textContent(), 'Reachable now');
    assert.equal(requests.every(url => new URL(url).origin === new URL(session.url).origin), true, 'setup must only use its loopback origin');
    assert.deepEqual(errors, []);
    console.log('PASS real setup -> draft-preserving preferences -> private identity/config/state -> saved-language/theme Home; both languages/themes pass 320px and WCAG AA; keyboard and no-JS controls work.');
  } catch (error) {
    failure = error;
    throw error;
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'finished');
    const code = await done;
    for (const name of ['session.tmp', 'session.json', 'completed.tmp', 'completed.json', 'stop']) await fs.rm(path.join(directory, name), { force: true });
    await fs.rmdir(directory);
    if (code !== 0 && !failure) throw new Error(`setup fixture exited ${code}: ${output}`);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
