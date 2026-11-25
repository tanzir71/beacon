// Opt-in proof against two real application runtimes, owned by a race-built Go
// test binary. The public fixture API supplies no invented peers or deliveries.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  assert.ok(process.env.BEACON_HOME_BROWSER_TEST_BINARY, 'set the opt-in race-built command test binary');
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-home-browser-'));
  let output = '', browser, exited = false;
  const child = spawn(process.env.BEACON_HOME_BROWSER_TEST_BINARY, ['-test.run=^TestHomeBrowserApplicationFixture$', '-test.v'], {
    env: { ...process.env, BEACON_HOME_BROWSER_DIRECTORY: directory }, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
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
      assert.equal(exited, false, 'application fixture exited before readiness');
      assert.ok(Date.now() < deadline, 'application fixture did not become ready');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    // Capabilities stay in memory and the owned file; never print session data.
    browser = await chromium.launch({ headless: true });
    const page = await browser.newPage({ viewport: { width: 1440, height: 960 }, colorScheme: 'dark' });
    const errors = [];
    const scriptRequests = [];
    page.on('request', request => { if (request.resourceType() === 'script') scriptRequests.push(new URL(request.url()).pathname); });
    page.on('pageerror', error => errors.push(String(error)));
    await page.goto(`${session.url}/#operator=${session.token}`);
    const peer = page.locator(`.home-peer[data-peer="${session.peer}"]`);
    await peer.waitFor({ timeout: 10000 });
    // B1 deliberately exposes the authenticated peer ID; signed profile/name
    // introductions belong to the later identity milestone.
    assert.equal(await peer.locator('h3').textContent(), session.peerID);
    assert.equal(await page.locator(`.home-peer[data-peer="${session.own}"]`).count(), 0);
    await page.locator('#home-sites .home-site').waitFor();
    await page.evaluate(() => document.fonts.ready);
    assert.equal(scriptRequests.includes('/_beacon/chat.js'), false, 'Home must not load chat');
    assert.equal(scriptRequests.includes('/_beacon/sites.js'), false, 'Home must not load hosting controls');
    const localizedError = await page.request.post(`${session.url}/_beacon/api/rescan`, { headers: { 'X-Beacon-Operator': session.token, 'Accept-Language': 'bn-Latn', Origin: session.url } });
    assert.equal(localizedError.status(), 403);
    assert.match(await localizedError.text(), /Dashboard refresh kore abar cheshta korun/);
    const noScript = await browser.newContext({ javaScriptEnabled: false, locale: 'bn-BD' });
    const fallback = await noScript.newPage();
    await fallback.goto(session.url);
    assert.equal(await fallback.locator('html').getAttribute('lang'), 'bn-Latn');
    assert.equal(await fallback.locator('#page-title').textContent(), 'Ekhon ja pawa jay');
    assert.equal(await fallback.locator('#qr-dialog button[aria-label="QR code bondho korun"]').count(), 1);
    await noScript.close();
    assert.match(await page.locator('#home-sites').textContent(), /notes/i);
    const snapshot = await page.request.get(`${session.url}/_beacon/api/people`, { headers: { 'X-Beacon-Operator': session.token } });
    const facts = await snapshot.json();
    assert.equal(facts.discovery_available, true);
    assert.equal(facts.people.some(person => person.id === session.peer && person.peer_id === session.peerID && person.reachable && person.transport === 'LAN'), true);
    const body = 'Home browser to real encrypted event store';
    await peer.locator('button').click();
    await page.locator('#message-compose').waitFor();
    assert.equal(scriptRequests.filter(path => path === '/_beacon/chat.js').length, 1, 'the real chat code loads once on demand');
    assert.equal(await page.locator('#message-peer').inputValue(), session.peer);
    await page.locator('#message-body').fill(body);
    await page.locator('#message-send').click();
    const message = page.locator('.message-row').filter({ has: page.locator('.message-body', { hasText: body }) });
    await message.getByText(/Delivered/).waitFor({ timeout: 15000 });
    // The current Events owner stores the coarse "beacon" delivery path;
    // transport-specific path labels remain a separate B2 requirement.
    assert.match(await message.textContent(), /Delivered · beacon/);
    const received = await page.request.get(`${session.otherURL}/_beacon/api/messages?peer=${session.own}`, { headers: { 'X-Beacon-Operator': session.otherToken } });
    assert.equal(received.status(), 200);
    assert.equal((await received.json()).messages.some(item => item.body === body && item.from === session.own && item.to === session.peer), true, 'the other real node must store the received message');
    await page.locator('nav a[href="#home"]').click();
    await peer.waitFor();
    if (process.env.BEACON_HOME_SCREENSHOTS) {
      await fs.mkdir(process.env.BEACON_HOME_SCREENSHOTS, { recursive: true });
      await page.screenshot({ path: path.join(process.env.BEACON_HOME_SCREENSHOTS, 'home-real-nodes.png'), fullPage: true });
    }
    await fs.writeFile(path.join(directory, 'disconnect'), 'stop the second Links owner');
    await peer.waitFor({ state: 'detached', timeout: 10000 });
    assert.match(await page.locator('#home-network-state').textContent(), /last minute/);
    assert.equal(await page.locator('#home-sites .home-site').count(), 1, 'remote Links failure must leave the local site available');
    assert.deepEqual(errors, []);
    console.log('PASS real Home -> operator API -> authenticated LAN -> encrypted event store -> delivery ACK; remote disconnect withdraws Home peer while local Sites stays available.');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'finished');
    const code = await done;
    // Only known fixture files in this freshly created directory are removed.
    for (const name of ['session.tmp', 'session.json', 'disconnect', 'disconnected', 'stop']) await fs.rm(path.join(directory, name), { force: true });
    await fs.rmdir(directory);
    if (code !== 0) throw new Error(`application fixture exited ${code}: ${output}`);
    console.log(output.trim());
  }
})().catch(error => {
  console.error(String(error.stack || error).replace(/operator=[a-f0-9]{64}/gi, 'operator=[redacted]'));
  process.exitCode = 1;
});
