// Home evidence/lifecycle browser proof. All peer data here is test-only.
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs/promises');
const path = require('node:path');
const { fixtureAsset } = require('./fixture-assets.cjs');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');

(async () => {
  const key = 'b'.repeat(64), own = 'a'.repeat(64), token = '1234'.repeat(16);
  let age = 0, name = '<img src=x onerror="window.injected=true">';
  let discovery = true, invalidClock = false, failure = 0, held = false;
  let peopleReads = 0, messageReads = 0;
  const pending = new Set(), errors = [];
  const snapshot = () => {
    const now = Math.floor(Date.now() / 1000);
    const peer = { id: key, name, peer_id: 'authenticated-peer', reachable: true, transport: 'LAN', last_seen: now - age };
    return { available: true, discovery_available: discovery, observed_at: invalidClock ? null : now, identity: { public_key: own, name: 'This device' }, people: [
      peer,
      { ...peer, id: 'c'.repeat(64), name: 'Stale', last_seen: now - 90 },
      { ...peer, id: 'd'.repeat(64), name: 'Disconnected', reachable: false },
      { ...peer, id: 'e'.repeat(64), name: 'Internet path', transport: 'Internet' },
      { ...peer, id: own, name: 'Own identity' },
      { ...peer, id: 'f'.repeat(64), name: 'Future evidence', last_seen: now + 60 },
      { ...peer, id: 'bad', name: 'Malformed identity' },
      { ...peer, id: 'legacy:fixture', name: 'Unsigned legacy', legacy: true },
    ] };
  };
  const json = (res, value) => { res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(value)); };
  const server = http.createServer(async (req, res) => {
    try {
      const url = new URL(req.url, 'http://fixture.test');
      if (url.pathname === '/_beacon/api/people') {
        peopleReads++;
        assert.equal(req.headers['x-beacon-operator'], token);
        if (failure) { res.writeHead(failure); res.end('Unavailable'); return; }
        if (held) { pending.add(res); res.on('close', () => pending.delete(res)); return; }
        json(res, snapshot()); return;
      }
      if (url.pathname === '/_beacon/api/messages') { messageReads++; json(res, { messages: [] }); return; }
      if (url.pathname === '/_beacon/api/apps') { json(res, [{ slug: 'notes', name: 'Local notes', status: 'ready', visibility: 'local', urls: { path: '/notes/' } }]); return; }
      if (url.pathname === '/_beacon/api/status') { json(res, { csrf_token: 'fixture', network: {} }); return; }
      if (url.pathname === '/_beacon/api/events') { res.writeHead(200, { 'Content-Type': 'text/event-stream' }); res.write(': fixture\n\n'); return; }
      if (url.pathname.startsWith('/_beacon/api/')) { json(res, {}); return; }
      const file = url.pathname === '/' ? 'index.html' : url.pathname.replace('/_beacon/', '');
      const asset = await fixtureAsset(file, req);
      if (!asset) { res.writeHead(404); res.end(); return; }
      res.setHeader('Content-Type', { html: 'text/html', js: 'text/javascript', css: 'text/css', woff2: 'font/woff2', svg: 'image/svg+xml', json: 'application/json' }[file.split('.').pop()]);
      res.end(asset);
    } catch (error) { errors.push(String(error)); res.writeHead(500); res.end(); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  let browser;
  try {
    browser = await chromium.launch({ headless: true });
    const page = await browser.newPage({ viewport: { width: 1440, height: 960 }, colorScheme: 'dark' });
    page.on('pageerror', error => errors.push(String(error)));
    const origin = `http://127.0.0.1:${server.address().port}`;
    await page.goto(`${origin}/#operator=${token}`);
    await page.locator('.home-peer').waitFor();
    assert.equal(await page.locator('.home-peer').count(), 1, 'only fresh authenticated non-self LAN evidence belongs in Home');
    assert.equal(await page.locator('.home-peer h3').textContent(), name);
    assert.equal(await page.locator('#home-network img').count(), 0);
    assert.equal(await page.evaluate(() => window.injected), undefined);
    assert.equal(await page.locator('#home-legacy').isVisible(), true);
    assert.equal(await page.locator('#home-sites .home-site').count(), 1);
    const left = await page.locator('#home-network').boundingBox(), right = await page.locator('.home-computer').boundingBox();
    assert.equal(left.x < right.x, true, 'network peers must precede the computer sidebar');
    await page.locator('.home-peer button').focus();
    const reads = peopleReads;
    await page.waitForTimeout(2300);
    assert.equal(peopleReads > reads && peopleReads <= reads + 2, true);
    assert.equal(await page.locator('.home-peer button').evaluate(node => node === document.activeElement), true, 'live updates must retain action focus');
    await page.locator('.home-peer button').click();
    await page.locator('#message-compose').waitFor();
    assert.equal(await page.locator('#message-peer').inputValue(), key);
    await page.locator('nav a[href="#home"]').click();
    await page.locator('.home-peer').waitFor();
    const messages = messageReads;
    await page.waitForTimeout(2200);
    assert.equal(messageReads, messages, 'Home must not fetch conversations');
    await page.evaluate(() => { Object.defineProperty(document, 'hidden', { configurable: true, value: true }); document.dispatchEvent(new Event('visibilitychange')); });
    const hiddenReads = peopleReads;
    await page.waitForTimeout(2200);
    assert.equal(peopleReads, hiddenReads);
    await page.evaluate(() => { delete document.hidden; document.dispatchEvent(new Event('visibilitychange')); });

    age = 57; name = 'Expiring peer';
    await page.getByRole('heading', { name, exact: true }).waitFor();
    held = true;
    await page.waitForTimeout(2100);
    assert.equal(pending.size > 0, true, 'next peer request must be stalled for the expiry proof');
    await page.locator('.home-peer').waitFor({ state: 'detached', timeout: 2500 });
    assert.match(await page.locator('#home-network-state').textContent(), /last minute/);
    held = false; age = 90;
    for (const res of pending) json(res, snapshot());
    await page.waitForTimeout(100);
    assert.equal(await page.locator('.home-peer').count(), 0);

    age = 0; name = 'Recovered peer';
    await page.getByRole('heading', { name, exact: true }).waitFor();
    failure = 503;
    await page.waitForFunction(() => document.querySelector('#home-network-state').textContent.includes('unavailable'));
    assert.equal(await page.locator('.home-peer').count(), 0, 'a failed snapshot must withdraw cached reach claims');
    assert.equal(await page.locator('#home-sites .home-site').count(), 1);
    failure = 0; discovery = false;
    await page.waitForFunction(() => document.querySelector('#home-network-state').textContent.includes('off or unavailable'));
    assert.equal(await page.locator('.home-peer').count(), 0);
    await page.locator('nav a[href="#people"]').click();
    await page.waitForFunction(() => document.querySelector('#identity-key').textContent.length === 64);
    assert.equal(await page.locator('#identity-key').textContent(), own, 'discovery off must not erase the local public identity');
    await page.locator('nav a[href="#home"]').click();
    discovery = true; invalidClock = true;
    await page.waitForFunction(() => document.querySelector('#home-network-state').textContent.includes('Previous entries'));
    assert.equal(await page.locator('.home-peer').count(), 0);
    invalidClock = false; failure = 403;
    await page.waitForFunction(() => document.querySelector('#home-network-state').textContent.includes('Private access unavailable'));
    assert.equal(await page.locator('.home-peer').count(), 0);
    failure = 0; name = `Live neighbour ${'x'.repeat(100)}`;
    await page.getByRole('heading', { name, exact: true }).waitFor();
    for (const language of ['en', 'bn']) {
      if (language === 'bn') await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
      for (const scheme of ['dark', 'light']) {
        await page.emulateMedia({ colorScheme: scheme });
        for (const width of [1440, 320]) {
          await page.setViewportSize({ width, height: 960 });
          assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
          if (process.env.BEACON_AXE) {
            await page.addScriptTag({ path: process.env.BEACON_AXE });
            assert.deepEqual(await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'] } })).violations), []);
          }
          if (process.env.BEACON_HOME_SCREENSHOTS) {
            await fs.mkdir(process.env.BEACON_HOME_SCREENSHOTS, { recursive: true });
            await page.screenshot({ path: path.join(process.env.BEACON_HOME_SCREENSHOTS, `home-${language}-${scheme}-${width}.png`), fullPage: true });
          }
        }
      }
    }
    assert.deepEqual(errors, []);
    console.log('PASS Home: live LAN-only evidence, 60s lease during stalled fetch, explicit failure/off/private/invalid-clock states, hidden polling, focus and message routing; both languages/themes, 320/1440px and axe.');
  } finally {
    if (browser) await browser.close();
    server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
