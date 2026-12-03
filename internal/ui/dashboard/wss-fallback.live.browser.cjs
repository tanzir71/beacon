// One browser scenario over the actual overlaid main fixture. No route/API mocks.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-wss-browser-'));
  let output = '', exited = false, browser;
  const child = spawn(process.env.BEACON_MAIN_WSS_TEST_BINARY, ['-test.run=^TestMainWSSLossKeepsAutomaticBeaconDeliverySmoke$', '-test.v', '-test.timeout=60s'], {env: {...process.env, BEACON_MAIN_WSS_BROWSER_DIRECTORY: directory}, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe']});
  child.stdout.on('data', data => { output += data; }); child.stderr.on('data', data => { output += data; });
  const done = new Promise((resolve, reject) => { child.on('error', reject); child.on('exit', code => { exited = true; resolve(code); }); });
  const read = async name => {
    const deadline = Date.now() + 25000;
    for (;;) {
      assert.equal(exited, false, output); assert.ok(Date.now() < deadline, `fixture timeout: ${name}`);
      try { return JSON.parse(await fs.readFile(path.join(directory, name), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT' && !(error instanceof SyntaxError)) throw error; await delay(20); }
    }
  };
  try {
    const session = await read('session.json');
    browser = await chromium.launch({headless: true});
    const page = await browser.newPage({viewport: {width: 320, height: 900}}); page.setDefaultTimeout(10000);
    const errors = []; page.on('pageerror', error => errors.push(String(error)));
    await page.goto(`${session.url}/?lang=en#operator=${session.token}`);
    await page.locator('nav a[href="#network"]').click();
    await page.locator('#reach-state').getByText('Internet', {exact: true}).waitFor();
    assert.equal(await page.locator('#reach-state .confirmed').count(), 1);
    await fs.writeFile(path.join(directory, 'cut'), 'cut');
    await read('delivered.json');
    await page.waitForFunction(() => document.querySelector('#reach-state')?.textContent.includes('This network only'));
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, '320px overflow');
    assert.deepEqual(errors, []);
    console.log('PASS actual main Internet-to-LAN reach in browser, private WSS+Beacon receipts/deduplication and unchanged-policy Beacon delivery after relay loss');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'cut'), 'cut'); await fs.writeFile(path.join(directory, 'finish'), 'finish');
    assert.equal(await done, 0, output);
    assert.equal(path.dirname(directory), path.resolve(os.tmpdir())); assert.ok(path.basename(directory).startsWith('beacon-wss-browser-'));
    await fs.rm(directory, {recursive: true, force: true});
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
