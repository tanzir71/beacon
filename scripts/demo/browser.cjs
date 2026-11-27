// Exercise the generated static preview without a Beacon server or API stub in
// the test server. All API responses must come from the published demo adapter.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const http = require('node:http');
const path = require('node:path');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || require.resolve('@playwright/test', { paths: [path.join(__dirname, '../accessibility')] }));
const axePath = process.env.BEACON_AXE || require.resolve('axe-core/axe.min.js', { paths: [path.join(__dirname, '../accessibility')] });

(async () => {
  const requests = [], errors = [], outside = [];
  const landingFiles = new Set(['index.html', 'en/index.html', 'bn/index.html', 'favicon.ico', 'releases.json', ...['landing.js', 'landing.css', 'anek-latin.woff2', 'favicon.svg', 'favicon.ico'].map(name => 'assets/' + name)]);
  const files = new Set(['index.html', 'demo.js', 'demo.css', 'fixtures.json', 'site.html', ...['app.js', 'chat.js', 'sites.js', 'network.js', 'contacts.js', 'contacts.css', 'seeds.js', 'seeds.css', 'bundles.js', 'bundles.css', 'drills.js', 'drills.css', 'app.css', 'beam.svg', 'anek-latin.woff2', 'jetbrains-mono.woff2', 'OFL-Anek-Latin.txt', 'OFL-JetBrains-Mono.txt', ...['', 'paths/', 'contacts/', 'seeds/', 'bundles/', 'drills/', 'delivery/'].flatMap(area => ['en', 'bn'].map(locale => `i18n/${area}${locale}.json`))].map(name => '_beacon/' + name)]);
  const server = http.createServer(async (req, res) => {
    const url = new URL(req.url, 'http://fixture.test');
    requests.push(url.pathname);
    if (url.pathname === '/fixture-axe.min.js') {
      res.setHeader('Content-Type', 'text/javascript');
      res.end(await fs.readFile(axePath));
      return;
    }
    let landingFile = url.pathname.startsWith('/beacon/') ? url.pathname.slice('/beacon/'.length) : '';
    if (!landingFile || landingFile.endsWith('/')) landingFile += 'index.html';
    if (url.pathname.startsWith('/beacon/') && landingFiles.has(landingFile)) {
      res.setHeader('Content-Type', { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.ico': 'image/vnd.microsoft.icon', '.svg': 'image/svg+xml', '.woff2': 'font/woff2' }[path.extname(landingFile)]);
      res.end(await fs.readFile(path.join(__dirname, '../../docs', landingFile)));
      return;
    }
    const prefix = url.pathname.startsWith('/beacon/docs/demo/') ? '/beacon/docs/demo/' : '/beacon/demo/';
    let file = url.pathname.slice(prefix.length) || 'index.html';
    if (!url.pathname.startsWith(prefix) || !files.has(file)) { res.writeHead(404); res.end(); return; }
    try {
      res.setHeader('Content-Type', { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.ico': 'image/vnd.microsoft.icon', '.svg': 'image/svg+xml', '.woff2': 'font/woff2', '.txt': 'text/plain' }[path.extname(file)]);
      res.end(await fs.readFile(path.join(__dirname, '../../docs/demo', file)));
    } catch (error) { errors.push(String(error)); res.writeHead(500); res.end(); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  let browser;
  try {
    const origin = `http://127.0.0.1:${server.address().port}`;
    browser = await chromium.launch({ headless: true, ...(process.env.BEACON_CHROMIUM ? { executablePath: process.env.BEACON_CHROMIUM } : {}) });
    const context = await browser.newContext({ viewport: { width: 1440, height: 960 }, locale: 'en-US' });
    await context.route('**/*', route => {
      if (new URL(route.request().url()).origin === origin) return route.continue();
      outside.push(route.request().url());
      return route.abort();
    });
    const page = await context.newPage();
    page.on('pageerror', error => errors.push(String(error)));
    const base = `${origin}/beacon/docs/demo/`;
    await page.goto(base);
    await page.locator('.home-peer').waitFor();
    assert.equal(await page.locator('#demo-title').textContent(), 'Demo with sample data');
    assert.equal(await page.locator('#home-sites .home-site').count(), 2);
    assert.equal(await page.locator('.home-peer').count(), 1);
    assert.equal(await page.locator('#home-legacy').isVisible(), true);
    assert.equal(await page.evaluate(() => navigator.serviceWorker.getRegistrations().then(values => values.length)), 0);
    const probe = await page.evaluate(async () => ({ outside: (await fetch('https://example.invalid/forbidden')).status, unknown: (await fetch('/_beacon/api/unknown')).status }));
    assert.deepEqual(probe, { outside: 403, unknown: 403 });
    await page.locator('.home-peer button').click();
    await page.locator('#message-compose').waitFor();
    const body = '<img src=x onerror="window.injected=true"> sample message';
    await page.locator('#message-body').fill(body);
    await page.locator('#message-send').click();
    await page.waitForFunction(() => document.querySelector('#message-body').value === '');
    const sent = page.locator('.message-row').filter({ has: page.locator('.message-body', { hasText: body }) });
    await sent.waitFor();
    assert.match(await sent.textContent(), /Queued/);
    assert.doesNotMatch(await sent.textContent(), /Delivered/);
    assert.equal(await page.locator('#message-list img').count(), 0);
    assert.equal(await page.evaluate(() => window.injected), undefined);
    await page.reload();
    await page.locator('nav a[href="#people"]').click();
    await page.locator('#people-list .person-row').first().waitFor();
    await page.locator('#people-list .person-row button:enabled').click();
    await page.locator('#message-compose').waitFor();
    assert.equal(await page.getByText(body, { exact: true }).count(), 0, 'sample messages must not persist across reload');
    await page.locator('nav a[href="#home"]').click();
    await page.locator('[data-add-folder]').first().click();
    await page.locator('#folder-path').fill('/sample/not-a-real-folder');
    await page.locator('#folder-register').click();
    await page.waitForFunction(() => document.querySelector('#folder-state').textContent.includes('unavailable in the demo'));
    await page.getByRole('button', { name: 'Close folder instructions' }).click();
    await page.locator('#home-sites a').first().click();
    await page.waitForURL(base + 'site.html');
    assert.match(await page.locator('main').textContent(), /Demo with sample data/);
    await page.getByRole('link', { name: 'Return to the Beacon demo' }).click();
    await page.locator('.home-peer').waitFor();
    await page.locator('nav a[href="#sites"]').click();
    await page.locator('.card-actions-toggle').first().click();
    assert.equal(await page.locator('[data-action="qr"]').first().isDisabled(), true);
    await page.locator('#sharing-toggle').click();
    await page.locator('#local-https-toggle').click();
    await page.waitForFunction(() => document.querySelector('#local-https-state').textContent.includes('unavailable in the demo'));
    await page.locator('#sharing-close').click();
    for (const language of ['en', 'bn']) {
      if (language === 'bn') await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
      for (const scheme of ['dark', 'light']) {
        await page.emulateMedia({ colorScheme: scheme });
        for (const width of [1440, 320]) {
          await page.setViewportSize({ width, height: 960 });
          for (const area of ['home', 'people', 'messages', 'sites', 'network', 'safety']) {
            await page.locator(`nav a[href="#${area}"]`).click();
            if (area === 'network') {
              await page.locator('#network-bundles').waitFor();
              assert.equal(await page.locator('#bundle-export-form').isVisible(), false, 'the static demo must not offer private bundle jobs');
              assert.ok(await page.locator('#bundle-state').textContent(), 'offline-file guidance must be localized and visible');
              await page.locator('#network-drill').waitFor();
              assert.equal(await page.locator('#drill-form').isVisible(), false, 'the static demo must not admit practice drills');
              assert.ok(await page.locator('#drill-state').textContent(), 'drill guidance must be visible');
            }
            assert.equal(await page.locator('#demo-title').isVisible(), true);
            assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, `${language}/${scheme}/${width}/${area} overflow`);
            {
              // Serve the test auditor on the same origin; retain the demo's
              // actual CSP rather than allowing inline injection for testing.
              await page.addScriptTag({ url: origin + '/fixture-axe.min.js' });
              const violations = await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'] } })).violations);
              assert.deepEqual(violations, [], `${language}/${scheme}/${width}/${area}`);
            }
          }
          if (process.env.BEACON_DEMO_SCREENSHOTS) {
            await page.locator('nav a[href="#home"]').click();
            await fs.mkdir(process.env.BEACON_DEMO_SCREENSHOTS, { recursive: true });
            await page.screenshot({ path: path.join(process.env.BEACON_DEMO_SCREENSHOTS, `demo-${language}-${scheme}-${width}.png`), fullPage: true });
          }
        }
      }
    }
    // The same output also works when /docs is the eventual Pages source.
    await page.goto(`${origin}/beacon/demo/`);
    await page.locator('.home-peer').waitFor();
    assert.equal(await page.locator('#demo-title').textContent(), 'Sample data diye demo');
    await page.goto(`${origin}/beacon/en/?lang=en`);
    await page.getByRole('link', { name: 'Try the sample demo' }).click();
    await page.waitForURL(url => url.pathname === '/beacon/demo/');
    await page.locator('.home-peer').waitFor();
    assert.equal(await page.locator('#demo-title').textContent(), 'Demo with sample data');
    await page.locator('.home-peer button').click();
    await page.locator('#message-compose').waitFor();
    assert.match(await page.locator('#message-list').textContent(), /example conversation/);
    assert.equal(requests.some(url => url.includes('/_beacon/api/')), false, 'the static server must receive no API request');
    assert.equal(requests.some(url => url === '/_beacon/anek-latin.woff2'), false, 'the font must stay within the project demo');
    for (const locale of ['en', 'bn']) assert.ok(requests.some(url => url.endsWith(`/_beacon/i18n/bundles/${locale}.json`)), 'the static preview must load the actual offline-file language table');
    for (const locale of ['en', 'bn']) assert.ok(requests.some(url => url.endsWith(`/_beacon/i18n/drills/${locale}.json`)), 'the static preview must load the actual drill language table');
    assert.deepEqual(outside, []);
    assert.deepEqual(errors, []);
    await context.close();
    console.log('PASS static demo: shipped dashboard, sample-only messages/reset/site, refused hosting actions, zero HTTP API/outside requests/service workers, both static bases, all six areas in both languages/themes at 320/1440px and axe AA.');
  } finally {
    if (browser) await browser.close();
    server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
