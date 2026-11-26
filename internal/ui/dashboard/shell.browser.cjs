// Standalone browser regression checks. Uses test-only API fixtures, not product sample data.
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs/promises');
const path = require('node:path');
const { fixtureAsset } = require('./fixture-assets.cjs');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');

(async () => {
  const mutations = [];
  const errors = [];
  const streams = new Set();
  let failApps = false;
  let domainAvailable = false;
  let failMessages = false;
  let failSend = false;
  let registrationAvailable = false;
  let rejectRegistration = false;
  let registrationCalls = 0;
  let appsReads = 0;
  let localizedStatusNotice = false;
  const addonFixtureDigest = 'a'.repeat(64);
  let sharingBackendState = 'NotInstalled';
  let currentCSRF = 'fixture-csrf';
  const operatorNonce = '1234'.repeat(16);
  const received = [];
  const externalRequests = [];
  const registeredPaths = [];
  let sendBarrier = null;
  let sendStarted = () => {};
  let peopleReads = 0;
  let messageReads = 0;
  const ownKey = 'a'.repeat(64);
  const contactKey = 'b'.repeat(64);
  const injection = 'রাফি <img src=x onerror="window.injected=true">';
  const people = { available: true, identity: { public_key: ownKey, peer_id: 'own-peer', name: 'My device' }, people: [{ id: contactKey, name: injection, peer_id: 'peer-b', last_seen: 1700000000, reachable: false, transport: '' }] };
  const storedMessages = [{ id: 'incoming', from: contactKey, to: ownKey, body: injection, created_at: 1700000001, status: 'delivered', path: 'LAN · TCP' }, { id: 'failed', from: ownKey, to: contactKey, body: 'Earlier failed attempt', created_at: 1700000002, status: 'failed', path: '' }];
  let entries = [
    { slug: 'field-notes', name: 'Field notes', visibility: 'local', status: 'ready', type: 'static', urls: { path: '/field-notes/' } },
    { slug: 'command', name: 'A command site', visibility: 'lan', status: 'crashed', type: 'command', urls: { path: '/command/' }, databases: ['notes.sqlite'] },
    { slug: 'hidden', name: 'Hidden site', visibility: 'local', status: 'ready', hidden: true, type: 'static', urls: { path: '/hidden/' } },
  ];
  const externalServer = http.createServer((req, res) => {
    externalRequests.push({ url: req.url, operator: req.headers['x-beacon-operator'] });
    res.setHeader('Access-Control-Allow-Origin', '*');
    res.setHeader('Access-Control-Allow-Headers', '*');
    res.end('external test receiver');
  });
  await new Promise(resolve => externalServer.listen(0, '127.0.0.1', resolve));
  const externalURL = `http://127.0.0.1:${externalServer.address().port}/_beacon/api/capture`;
  const server = http.createServer(async (req, res) => {
    try {
      const url = new URL(req.url, 'http://localhost');
      received.push({ url: req.url, operator: req.headers['x-beacon-operator'], referer: req.headers.referer });
      const json = value => { res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(value)); };
      if (/^\/_beacon\/api\/(people|messages|sites)$/.test(url.pathname) && req.headers['x-beacon-operator'] !== operatorNonce) {
        res.writeHead(403); res.end('Private operator access unavailable. Open from the OS launcher or CLI.'); return;
      }
      if (url.pathname === '/_beacon/api/operator-redirect') { res.writeHead(302, { Location: externalURL }); res.end(); return; }
      if (url.pathname === '/_beacon/api/operator-static-redirect') { res.writeHead(302, { Location: '/field-notes/' }); res.end(); return; }
      if (url.pathname === '/_beacon/api/people') {
        peopleReads++;
        if (!domainAvailable) { res.writeHead(503); res.end('People unavailable'); return; }
        return json({ ...people, discovery_available: true, observed_at: Math.floor(Date.now() / 1000) });
      }
      if (url.pathname === '/_beacon/api/messages' && req.method === 'GET') {
        messageReads++;
        if (!domainAvailable || failMessages) { res.writeHead(503); res.end('Messages unavailable'); return; }
        const peer = url.searchParams.get('peer');
        return json({ messages: storedMessages.filter(message => message.from === peer || message.to === peer) });
      }
      if (req.method === 'POST') {
        let body = '';
        for await (const chunk of req) body += chunk;
        if (url.pathname === '/_beacon/api/messages') {
          sendStarted();
          if (sendBarrier) await sendBarrier;
          if (req.headers['x-beacon-csrf'] !== currentCSRF || req.headers.origin !== `http://127.0.0.1:${server.address().port}`) { res.writeHead(403); res.end('CSRF or origin refused'); return; }
          if (!domainAvailable || failSend) { res.writeHead(503); res.end('Messaging unavailable'); return; }
        } else assert.equal(req.headers['x-beacon-csrf'], currentCSRF);
        const payload = JSON.parse(body || '{}');
        if (url.pathname === '/_beacon/api/sites') {
          if (req.headers.origin !== `http://127.0.0.1:${server.address().port}`) { res.writeHead(403); res.end('Origin refused'); return; }
          registrationCalls++;
          if (!registrationAvailable) { res.writeHead(503); res.end('Site registration unavailable'); return; }
          if (rejectRegistration) { res.writeHead(400); res.end(`Existing folder required: ${injection}`); return; }
          registeredPaths.push(payload.path);
          entries.push({ slug: 'registered-site', name: 'Registered local site', visibility: 'local', status: 'ready', urls: { path: '/registered-site/' } });
          currentCSRF = 'fixture-after-registration';
        }
        mutations.push({ path: url.pathname, payload });
        if (url.pathname === '/_beacon/api/messages') {
          const message = { id: `sent-${storedMessages.length}`, from: ownKey, to: payload.recipient, body: payload.body, created_at: 1700000010, status: 'queued', path: '' };
          storedMessages.push(message); res.statusCode = 202; return json(message);
        }
        const settings = url.pathname.match(/\/apps\/([^/]+)\/settings$/);
        if (settings) Object.assign(entries.find(entry => entry.slug === settings[1]), payload);
        res.writeHead(204); res.end(); return;
      }
      if (url.pathname === '/_beacon/api/events') {
        res.writeHead(200, { 'Content-Type': 'text/event-stream' }); res.write(': ready\n\n');
        streams.add(res); req.on('close', () => streams.delete(res)); return;
      }
      if (url.pathname === '/_beacon/api/apps') {
        appsReads++;
        if (failApps) { res.writeHead(503); res.end('fixture outage'); return; }
        return json(entries);
      }
      if (url.pathname === '/_beacon/api/status') return json({ csrf_token: currentCSRF, ports: { http: 7777 }, network: { lan_ip: '192.168.1.7' }, https: localizedStatusNotice ? { warning: req.headers['accept-language']?.startsWith('bn') ? 'Fixture HTTPS-er dike nojor din.' : 'Fixture HTTPS needs attention.' } : {}, sharing: { public: [] }, warnings: localizedStatusNotice ? ['public_sharing_active: ' + (req.headers['accept-language']?.startsWith('bn') ? 'Fixture internet-e shobar jonno khola.' : 'Fixture public sharing is active.')] : [] });
      if (url.pathname === '/_beacon/api/urls') return json([{ kind: 'current', url: `http://127.0.0.1:${server.address().port}/` }, ...(localizedStatusNotice ? [{ kind: 'tailscale', state: sharingBackendState, message: sharingBackendState === 'Stopped' ? 'Fixture not installed words are diagnostic data.' : req.headers['accept-language']?.startsWith('bn') ? 'Fixture Tailscale install kora nei.' : 'Fixture Tailscale is not installed.' }] : [])]);
      if (url.pathname === '/_beacon/api/addons') return json([{ name: 'php', title: 'PHP', available: true, installed: false, ...(localizedStatusNotice ? { description: req.headers['accept-language']?.startsWith('bn') ? 'Fixture PHP app chalate baroti file.' : 'Fixture files for PHP apps.', message: (req.headers['accept-language']?.startsWith('bn') ? 'Fixture SHA-256 jachai meleni. ' : 'Fixture SHA-256 verification failed. ') + addonFixtureDigest } : {}) }]);
      if (url.pathname.startsWith('/_beacon/api/logs/')) return json({ status: 'crashed', logs: 'fixture command output', attempts: 5 });
      if (url.pathname.startsWith('/_beacon/api/databases/')) return json({ tables: [{ name: 'notes', columns: ['id'], rows: [[1]] }] });
      if (url.pathname === '/field-notes/') { res.end('Fixture site opened'); return; }
      const name = url.pathname === '/' ? 'index.html' : url.pathname.replace('/_beacon/', '');
      const asset = await fixtureAsset(name, req);
      if (!asset) { res.writeHead(404); res.end(); return; }
      res.setHeader('Content-Type', { html: 'text/html', js: 'text/javascript', css: 'text/css', woff2: 'font/woff2', svg: 'image/svg+xml', json: 'application/json' }[name.split('.').pop()]);
      res.end(asset);
    } catch (error) { errors.push(String(error)); res.writeHead(500); res.end('fixture failure'); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  let browser;
  try {
    browser = await chromium.launch({ headless: true });
    const page = await browser.newPage({ viewport: { width: 1440, height: 960 }, colorScheme: 'dark' });
    page.on('pageerror', error => errors.push(String(error)));
    page.on('dialog', dialog => dialog.accept());
    const origin = `http://127.0.0.1:${server.address().port}`;
    await page.goto(`${origin}/#operator=${operatorNonce}`);
    await page.locator('#home-sites[aria-busy="false"]').waitFor();
    assert.equal(received.some(request => /\/_beacon\/(chat|sites)\.js$/.test(request.url)), false, 'Home must not eagerly load either feature script');
    assert.equal(page.url(), `${origin}/#home`, 'launcher capability must be removed before application use');
    assert.equal(await page.evaluate(() => sessionStorage.getItem('beacon.operator')), operatorNonce);
    assert.equal(await page.evaluate(() => localStorage.getItem('beacon.operator')), null, 'operator capability must not persist in localStorage');
    assert.equal(await page.locator('#page-title').textContent(), 'Reachable now');
    assert.equal(await page.locator('#area-sites').isVisible(), false);
    assert.equal(await page.locator('.home-site').count(), 2);
    assert.equal(await page.locator('#home-sites').getByText('Hidden site').count(), 0);
    assert.equal(await page.locator('#home-sites a[href="/command/"]').count(), 0);
    assert.match(await page.locator('#home-sites').innerText(), /Stopped after repeated failures/);
    assert.equal(mutations.length, 0, 'loading shell must not mutate sharing or trust');
    assert.equal(await page.evaluate(async () => { const tables = await Promise.all(['en', 'bn'].map(locale => fetch(new URL('i18n/' + locale + '.json', assetBase)).then(response => response.json()))); return JSON.stringify(Object.keys(tables[0]).sort()) === JSON.stringify(Object.keys(tables[1]).sort()); }), true);
    await page.locator('#home-sites').getByRole('link', { name: 'Open Field notes', exact: true }).click();
    assert.match(await page.locator('body').innerText(), /Fixture site opened/);
    await page.goto(origin);
    await page.locator('#home-sites[aria-busy="false"]').waitFor();
    await page.locator('#area-home [data-add-folder]').click();
    assert.equal(await page.locator('#folder-path').evaluate(node => node === document.activeElement), true);
    await page.locator('#folder-open').click();
    await page.waitForFunction(() => document.querySelector('#folder-state').textContent.includes('Folder opened'));
    await page.keyboard.press('Escape');
    assert.equal(mutations.at(-1).path, '/_beacon/api/open-folder');

    for (const name of ['messages', 'people', 'network', 'safety']) {
      await page.locator(`nav a[href="#${name}"]`).click();
      await page.locator(`nav a[href="#${name}"][aria-current="page"]`).waitFor();
      if (name === 'messages') {
        await page.locator('#message-peer').fill(contactKey);
        await page.locator('#conversation-form button').click();
        await page.waitForFunction(() => document.querySelector('#conversation-state').textContent.includes('unavailable'));
        assert.equal(await page.locator('#message-compose').isVisible(), false);
      }
      if (name === 'people') await page.waitForFunction(() => document.querySelector('#people-state').textContent.includes('unavailable'));
      // People now has a real discovery owner; an outage must remain explicit
      // without claiming that the implemented protocol does not exist.
      if (name === 'network') await page.waitForFunction(() => document.querySelector('#paths-state').textContent.includes('Delivery-path status is unavailable'));
      assert.match(await page.locator(`#area-${name}`).innerText(), name === 'people' ? /Previous entries do not prove current reach/ : name === 'network' ? /Delivery-path status is unavailable/ : /not implemented/);
      assert.equal(await page.locator(`nav a[href="#${name}"]`).getAttribute('aria-current'), 'page');
    }
    await page.locator('nav a[href="#network"]').click();
    assert.match(await page.locator('#local-network-facts').innerText(), /7777.*192\.168\.1\.7/);
    await page.locator('nav a[href="#sites"]').click();
    await page.locator('#app-grid[aria-busy="false"]').waitFor();
    assert.equal(await page.locator('.app-card').count(), 2);
    await page.locator('#app-search').focus();
    await page.keyboard.press('Tab');
    assert.equal(await page.locator('#hidden-apps-toggle').evaluate(node => node === document.activeElement), true);
    await page.keyboard.press('Tab');
    assert.equal(await page.locator('.app-card > a').first().evaluate(node => node === document.activeElement), true);
    await page.keyboard.press('Tab');
    assert.equal(await page.locator('.card-actions-toggle').first().evaluate(node => node === document.activeElement), true);
    await page.keyboard.press('Enter');
    await page.keyboard.press('Tab');
    assert.equal(await page.locator('.card-actions button').first().evaluate(node => node === document.activeElement), true);
    await page.locator('.app-card').first().getByRole('button', { name: 'Pin to top', exact: true }).click();
    await page.waitForFunction(() => apps[0].pinned === true);
    assert.deepEqual(mutations.at(-1).payload, { pinned: true });
    await page.locator('#hidden-apps-toggle').click();
    assert.equal(await page.locator('.app-card').count(), 3);
    const command = page.locator('.app-card').filter({ hasText: 'A command site' });
    await command.locator('.card-actions-toggle').click();
    await command.getByRole('button', { name: 'View logs', exact: true }).click();
    await page.waitForFunction(() => document.querySelector('#log-output').textContent === 'fixture command output');
    await page.keyboard.press('Escape');
    await command.locator('.card-actions-toggle').click();
    await command.getByRole('button', { name: /Browse database/ }).click();
    await page.locator('#database-content td').waitFor();
    assert.equal(await page.locator('#database-content td').textContent(), '1');
    await page.keyboard.press('Escape');
    await page.locator('#sharing-toggle').click();
    assert.equal(await page.locator('#sharing-close').evaluate(node => node === document.activeElement), true);
    await page.locator('#funnel-apps').getByRole('button', { name: 'Share…' }).first().click();
    assert.equal(await page.locator('#funnel-confirm').isDisabled(), true);
    await page.locator('#funnel-confirmation').fill('wrong');
    assert.equal(await page.locator('#funnel-confirm').isDisabled(), true);
    await page.locator('#funnel-confirmation').fill('field-notes');
    await page.locator('#funnel-confirm').click();
    await page.waitForFunction(() => !document.querySelector('#funnel-dialog').open);
    assert.equal(mutations.at(-1).path, '/_beacon/api/sharing/funnel/field-notes');
    assert.deepEqual(mutations.at(-1).payload, { enabled: true, confirmation: 'field-notes' });
    await page.locator('#sharing-close').click();
    await page.locator('#addons-toggle').click();
    await page.locator('#addons-list').getByRole('button', { name: 'Install', exact: true }).click();
    await page.waitForFunction(() => !document.querySelector('#addons-list button').disabled);
    assert.equal(mutations.at(-1).path, '/_beacon/api/addons/php');
    await page.locator('#addons-close').click();
    await page.locator('.skip-link').focus();
    await page.keyboard.press('Enter');
    assert.equal(await page.locator('#area-sites').isVisible(), true, 'skip link must not navigate away from Sites');

    for (const scheme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: scheme });
      for (const width of [1440, 320]) {
        await page.setViewportSize({ width, height: 960 });
        for (const name of ['home', 'sites', 'messages', 'people', 'network', 'safety']) {
          await page.locator(`nav a[href="#${name}"]`).click();
          await page.locator(`nav a[href="#${name}"][aria-current="page"]`).waitFor();
          assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, `${scheme} ${width} ${name} overflows`);
          if (process.env.BEACON_AXE) {
            await page.addScriptTag({ path: process.env.BEACON_AXE });
            const violations = await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'] } })).violations);
            assert.deepEqual(violations, [], `${scheme} ${width} ${name}: ${JSON.stringify(violations)}`);
          }
          if (process.env.BEACON_SCREENSHOTS && name === 'home') await page.screenshot({ path: path.join(process.env.BEACON_SCREENSHOTS, `beacon-shell-${scheme}-${width}.png`), fullPage: true });
        }
      }
    }
    await page.locator('#theme-toggle').click();
    assert.equal(await page.evaluate(() => localStorage.getItem('beacon.theme')), 'dark');
    localizedStatusNotice = true;
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    assert.equal(await page.locator('html').getAttribute('lang'), 'bn-Latn');
    // bn-Latn falls back to Bengali-script CLDR dates in current browsers.
    // Check both real date formatters without transliterating user content.
    assert.deepEqual(await page.evaluate(() => {
      const dates = [timestamp(1700000000), beaconSites.formatModified(1700000000000)];
      return { latin: dates.every(value => /[0-9]/.test(value) && !/[\u0980-\u09ff]/.test(value)), invalidTime: timestamp(0), invalidModified: beaconSites.formatModified(NaN) };
    }), { latin: true, invalidTime: 'Obostha jana nei', invalidModified: '' });
    await page.locator('#public-sharing-warning').getByText(/Fixture internet-e shobar jonno khola/).waitFor();
    await page.locator('nav a[href="#sites"]').click();
    await page.locator('#app-grid[aria-busy="false"]').waitFor();
    assert.equal(await page.locator('#app-search').getAttribute('placeholder'), 'Local site khujun');
    assert.equal(await page.locator('#sharing-toggle').getAttribute('aria-label'), 'Share korar option khulun');
    await page.locator('#sharing-toggle').click();
    await page.locator('#sharing-urls').getByText('Fixture Tailscale install kora nei.').waitFor();
    assert.equal(await page.locator('#sharing-urls a[href="https://tailscale.com/download"]').count(), 1, 'Banglish missing-client state must retain the install action');
    await page.waitForFunction(() => document.querySelector('#local-https-state').textContent.includes('Fixture HTTPS-er dike nojor din.'));
    sharingBackendState = 'Stopped';
    await page.evaluate(() => refreshSharing());
    assert.equal(await page.locator('#sharing-urls a[href="https://tailscale.com/download"]').count(), 0, 'diagnostic words must not determine machine state');
    sharingBackendState = 'NotInstalled';
    await page.evaluate(() => refreshSharing());
    await page.locator('#sharing-close').click();
    const beforeAddonLanguageReads = mutations.length;
    await page.locator('#addons-toggle').click();
    await page.locator('#addons-list').getByText('Fixture PHP app chalate baroti file.').waitFor();
    await page.locator('#addons-list').getByText('Fixture SHA-256 jachai meleni.').waitFor();
    assert.equal(await page.locator('#addons-panel').evaluate(node => node.scrollWidth <= node.clientWidth), true, 'a real checksum-length diagnostic must fit the 320px drawer');
    // The mobile drawer covers the rail; close it to use global preferences.
    await page.locator('#addons-close').click();
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    await page.locator('#addons-toggle').click();
    await page.locator('#addons-list').getByText('Fixture files for PHP apps.').waitFor();
    await page.locator('#addons-list').getByText('Fixture SHA-256 verification failed.').waitFor();
    assert.equal(await page.locator('#addons-panel').evaluate(node => node.scrollWidth <= node.clientWidth), true, 'English checksum diagnostic must fit at 320px');
    await page.setViewportSize({ width: 1440, height: 900 });
    // At desktop size the open drawer and global language control coexist.
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    await page.locator('#addons-list').getByText('Fixture SHA-256 jachai meleni.').waitFor();
    await page.setViewportSize({ width: 320, height: 900 });
    assert.equal(await page.locator('#addons-panel').evaluate(node => node.scrollWidth <= node.clientWidth), true, 'refreshed Banglish diagnostic must fit at 320px');
    if (process.env.BEACON_SCREENSHOTS) await page.screenshot({ path: path.join(process.env.BEACON_SCREENSHOTS, 'beacon-addon-diagnostics-bn320.png') });
    assert.equal(mutations.length, beforeAddonLanguageReads, 'changing add-on language must not install, start, stop or remove anything');
    await page.locator('#addons-close').click();

    await page.locator('.card-actions-toggle').first().click();
    await page.locator('.card-actions').first().getByRole('button', { name: 'Folder khulun', exact: true }).waitFor();
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, 'Banglish action labels must fit at 320px');
    await page.locator('.card-actions').first().getByRole('button', { name: 'QR dekhan', exact: true }).click();
    await page.locator('#qr-dialog button[aria-label="QR code bondho korun"]').click();
    await page.locator('#sharing-toggle').click();
    await page.locator('#sharing-urls').getByText('Ekhonkar address', { exact: true }).waitFor();
    await page.locator('#sharing-urls').getByRole('button', { name: 'Copy korun', exact: true }).waitFor();
    const stableSharing = await page.evaluate(async () => {
      const link = document.querySelector('#sharing-urls a.network-address');
      const copy = document.querySelector('#sharing-urls button');
      copy.focus();
      await window.beaconSites.refreshSharing();
      return { sameLink: link === document.querySelector('#sharing-urls a.network-address'), sameFocus: copy === document.activeElement };
    });
    assert.deepEqual(stableSharing, { sameLink: true, sameFocus: true }, 'unchanged address refresh must retain its visible link and keyboard focus');
    assert.match(await page.locator('#sharing-urls a.network-address').evaluate(node => getComputedStyle(node).fontFamily), /JetBrains Mono/);
    assert.equal(await page.locator('#local-https-toggle').textContent(), 'Local HTTPS chalu korun');
    await page.locator('#funnel-apps').getByRole('button', { name: 'Share korun…', exact: true }).first().click();
    assert.match(await page.locator('#funnel-dialog').textContent(), /Internet-e je keu at ghonta/);
    assert.equal(await page.locator('#funnel-dialog label').textContent(), 'Onumoti dite nicher site-er nam likhun');
    await page.evaluate(() => document.fonts.load('14px "JetBrains Mono"'));
    assert.match(await page.locator('#funnel-slug').evaluate(node => getComputedStyle(node).fontFamily), /JetBrains Mono/);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, 'Banglish sharing confirmation must fit at 320px');
    if (process.env.BEACON_AXE) {
      const violations = await page.evaluate(async () => {
        const result = await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'] } });
        return result.violations;
      });
      assert.deepEqual(violations, []);
    }
    if (process.env.BEACON_SCREENSHOTS) await page.screenshot({ path: path.join(process.env.BEACON_SCREENSHOTS, 'beacon-banglish-public-dialog.png'), fullPage: true });
    await page.locator('#funnel-dialog button[aria-label="Public sharing-er onumoti bondho korun"]').click();
    await page.reload();
    await page.waitForFunction(() => document.documentElement.lang === 'bn-Latn');
    assert.equal(await page.locator('html').getAttribute('lang'), 'bn-Latn');
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    await page.locator('nav a[href="#home"]').click();
    entries = [{ slug: 'new-site', name: 'New real snapshot', status: 'ready', visibility: 'lan', urls: { path: '/new-site/' } }];
    for (const stream of streams) stream.write('event: apps-changed\ndata: {}\n\n');
    await page.locator('#home-sites').getByText('New real snapshot').waitFor();
    failApps = true;
    for (const stream of streams) stream.write('event: apps-changed\ndata: {}\n\n');
    await page.locator('#home-sites').getByText(/could not be loaded/).waitFor();
    assert.equal(await page.locator('.home-site').count(), 0, 'failed fetch must not claim stale sites are current');
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    assert.equal(await page.locator('.home-site').count(), 0);
    assert.match(await page.locator('#home-sites').textContent(), /talika load hoyni/);
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    assert.equal((await page.request.post(`${origin}/_beacon/api/messages`, { headers: { Origin: origin, 'X-Beacon-Operator': operatorNonce }, data: { recipient: contactKey, body: 'refused' } })).status(), 403);
    assert.equal((await page.request.post(`${origin}/_beacon/api/messages`, { headers: { Origin: 'http://elsewhere.test', 'X-Beacon-CSRF': 'fixture-csrf', 'X-Beacon-Operator': operatorNonce }, data: { recipient: contactKey, body: 'refused' } })).status(), 403);
    assert.equal((await page.request.post(`${origin}/_beacon/api/messages`, { headers: { Origin: origin, 'X-Beacon-CSRF': 'fixture-csrf', 'X-Beacon-Operator': operatorNonce }, data: { recipient: contactKey, body: 'unavailable' } })).status(), 503);
    domainAvailable = true;
    await page.locator('nav a[href="#people"]').click();
    await page.locator('.person-row').waitFor();
    assert.equal(await page.locator('.person-row h2').textContent(), injection);
    assert.match(await page.locator('.person-row').textContent(), /Not currently reachable/);
    assert.equal(await page.locator('#people-list img').count(), 0);
    assert.equal(await page.locator('#identity-key').textContent(), ownKey);
    people.people.push({ id: `legacy:127.0.0.1:${'1'.repeat(64)}`, name: `Legacy neighbour ${'x'.repeat(100)}`, peer_id: '', last_seen: 1700000000, reachable: false, transport: 'legacy-udp', legacy: true });
    const legacy = page.locator('.person-row').filter({ hasText: 'Legacy neighbour' });
    await legacy.waitFor();
    assert.match(await legacy.textContent(), /Status unavailable.*Legacy Beacon.*unsigned announcement.*messaging unavailable/);
    assert.equal(await legacy.locator('button').isDisabled(), true);
    await legacy.locator('button').evaluate(button => button.click());
    assert.equal(new URL(page.url()).hash, '#people');
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    assert.match(await legacy.textContent(), /Ag-er Beacon.*sign chara.*message pathano jabe na/);
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    for (const language of ['en', 'bn']) {
      if (language === 'bn') await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
      for (const scheme of ['dark', 'light']) {
        await page.emulateMedia({ colorScheme: scheme });
        for (const width of [320, 1440]) {
          await page.setViewportSize({ width, height: 900 });
          assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, 'legacy evidence must wrap within the viewport');
          if (process.env.BEACON_AXE) {
            await page.addScriptTag({ path: process.env.BEACON_AXE });
            const results = await page.evaluate(() => axe.run(document, { runOnly: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'] }));
            assert.deepEqual(results.violations.map(v => ({ id: v.id, nodes: v.nodes.map(n => n.target) })), [], `legacy-${language}-${scheme}-${width}`);
          }
        }
      }
    }
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    await page.setViewportSize({ width: 1440, height: 900 });
    people.people.pop();
    await page.waitForFunction(() => document.querySelectorAll('.person-row').length === 1);
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write'], { origin });
    await page.locator('#identity-copy').click();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), ownKey);
    const reads = peopleReads;
    await page.waitForTimeout(2300);
    assert.equal(peopleReads > reads && peopleReads <= reads + 2, true, 'People polling must be bounded near two seconds');
    await page.evaluate(() => { Object.defineProperty(document, 'hidden', { configurable: true, value: true }); document.dispatchEvent(new Event('visibilitychange')); });
    const hiddenReads = peopleReads;
    await page.waitForTimeout(2300);
    assert.equal(peopleReads, hiddenReads, 'polling must stop for hidden documents');
    await page.evaluate(() => { delete document.hidden; document.dispatchEvent(new Event('visibilitychange')); });
    await page.locator('.person-row button').click();
    await page.locator('#message-compose').waitFor();
    assert.equal(await page.locator('#message-peer').inputValue(), contactKey);
    assert.equal(await page.locator('.message-body').first().textContent(), injection);
    assert.match(await page.locator('.message-row').first().textContent(), /Delivered.*LAN · TCP/);
    assert.match(await page.locator('.message-row').nth(1).textContent(), /Failed/);
    assert.equal(await page.locator('#message-list img').count(), 0);
    assert.equal(await page.evaluate(() => window.injected), undefined);
    const draft = '<svg onload="window.injected=true">\nMessage while offline';
    await page.locator('#message-body').fill(draft);
    failSend = true;
    await page.locator('#message-send').click();
    await page.waitForFunction(() => document.querySelector('#send-state').textContent.includes('Acceptance not confirmed'));
    assert.equal(await page.locator('#message-body').inputValue(), draft);
    assert.equal(await page.locator('.message-row').count(), 2);
    failSend = false;
    await page.locator('#message-send').click();
    await page.waitForFunction(() => document.querySelector('#message-body').value === '');
    const sent = page.locator('.message-row').filter({ hasText: 'Message while offline' });
    await sent.waitFor();
    assert.equal(await sent.locator('.message-body').textContent(), draft);
    assert.match(await sent.textContent(), /Queued/);
    assert.doesNotMatch(await sent.textContent(), /Delivered|LAN/);
    assert.equal(await page.locator('#message-list svg').count(), 0);
    assert.equal(mutations.at(-1).payload.recipient, contactKey);
    storedMessages.at(-1).status = 'delivered';
    storedMessages.at(-1).path = 'LAN · QUIC';
    await page.waitForFunction(() => document.querySelector('.message-row:last-child').textContent.includes('LAN · QUIC'));
    // Controlled rendering fixture: a signed receipt is separate from the
    // earlier forwarding acceptance and can exist without local offer history.
    const receiptMessage = storedMessages.at(-1);
    receiptMessage.path = 'internet'; receiptMessage.first_path = 'internet-mailbox';
    receiptMessage.receipts = [{ kind: 'internet-mailbox', id: 'e'.repeat(64), received_at: 1700000020000 }];
    await page.setViewportSize({ width: 320, height: 960 });
    await sent.locator('.message-path-details summary').click();
    await sent.locator('.message-device-receipt').waitFor();
    assert.match(await sent.locator('.message-device-receipt').textContent(), /✓ Recipient confirmed arrival.*Internet mailbox.*Confirmed first/);
    await sent.locator('.message-path-details summary').focus();
    const selectDeliveryTheme = async theme => {
      await page.emulateMedia({ colorScheme: theme });
      for (let attempt = 0; attempt < 3 && await page.locator('html').getAttribute('data-beacon-theme') !== theme; attempt++) await page.locator('#theme-toggle').click();
      assert.equal(await page.locator('html').getAttribute('data-beacon-theme'), theme);
      assert.equal(await page.evaluate(() => getComputedStyle(document.documentElement).colorScheme), theme);
    };
    for (const theme of ['dark', 'light']) {
      await selectDeliveryTheme(theme);
      for (const language of ['en', 'bn']) {
        if (await page.locator('html').getAttribute('lang') !== (language === 'en' ? 'en' : 'bn-Latn')) await page.locator('#language-toggle').click();
        await page.waitForFunction(language => document.querySelector('.message-device-receipt')?.textContent.includes(language === 'en' ? 'Recipient confirmed arrival' : 'Recipient pouchhanor proman diyeche'), language);
        assert.equal(await sent.locator('details').evaluate(node => node.open), true);
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
        if (process.env.BEACON_AXE) {
          const result = await page.evaluate(() => axe.run(document, { runOnly: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'] }));
          assert.deepEqual(result.violations, []);
        }
        if (process.env.BEACON_SCREENSHOTS) {
          await page.locator('#message-body').focus();
          await page.evaluate(() => { document.querySelector('#message-list').scrollTop = document.querySelector('#message-list').scrollHeight; window.scrollTo(0, 0); });
          await page.screenshot({ path: path.join(process.env.BEACON_SCREENSHOTS, `receipt-${language}-${theme}.png`), fullPage: true });
        }
      }
    }
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => document.querySelector('.message-device-receipt')?.textContent.includes('Recipient confirmed arrival'));
    receiptMessage.paths = [{ kind: 'internet-mailbox', status: 'accepted', offers: 1, started_at: 1700000010000, finished_at: 1700000011000,
      outcomes: { delivered: 0, accepted: 1, failed: 0, unavailable: 0, interrupted: 0 },
      recent: [{ offer: 1, status: 'accepted', started_at: 1700000010000, finished_at: 1700000011000 }] }];
    await page.waitForFunction(() => document.querySelector('.message-row:last-child .message-path-details')?.textContent.includes('Accepted for forwarding'));
    assert.equal(await sent.locator('.message-device-receipt').count(), 1);
    await page.locator('#message-body').fill('Keep this unsent draft');
    failMessages = true;
    await page.waitForFunction(() => document.querySelector('#conversation-state').textContent.includes('last loaded snapshot'));
    assert.equal(await page.locator('.message-row').count(), 3);
    assert.equal(await page.locator('#message-body').inputValue(), 'Keep this unsent draft');
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    assert.equal(await page.locator('.message-row').count(), 3);
    await page.locator('#language-toggle').click();
    await page.waitForFunction(() => !document.querySelector('#language-toggle').disabled);
    failMessages = false;
    let releaseSend;
    sendBarrier = new Promise(resolve => { releaseSend = resolve; });
    const started = new Promise(resolve => { sendStarted = resolve; });
    await page.locator('#message-body').fill('First submitted message');
    await page.locator('#message-send').click();
    await started;
    await page.locator('#message-body').fill('New draft typed during send');
    await page.locator('#message-peer').fill('c'.repeat(64));
    await page.locator('#conversation-form button').click();
    releaseSend();
    sendBarrier = null;
    await page.waitForFunction(() => !sendingMessage);
    await page.locator('#message-peer').fill(contactKey);
    await page.locator('#conversation-form button').click();
    assert.equal(await page.locator('#message-body').inputValue(), 'New draft typed during send', 'accepted send must not erase a newer draft after conversation switching');
    for (const scheme of ['dark', 'light']) {
      await selectDeliveryTheme(scheme);
      for (const width of [1440, 320]) {
      await page.setViewportSize({ width, height: 960 });
      for (const name of ['people', 'messages']) {
        await page.locator(`nav a[href="#${name}"]`).click();
        await page.locator(`nav a[href="#${name}"][aria-current="page"]`).waitFor();
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, `functional ${name} ${width} overflows`);
        if (process.env.BEACON_AXE) {
          await page.addScriptTag({ path: process.env.BEACON_AXE });
          assert.deepEqual(await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'] } })).violations), []);
        }
      }
      }
    }
    await page.locator('nav a[href="#sites"]').click();
    const inactiveReads = [peopleReads, messageReads];
    await page.waitForTimeout(2300);
    assert.deepEqual([peopleReads, messageReads], inactiveReads, 'inactive domain panels must not poll');
    await page.locator('nav a[href="#home"]').click();
    await page.locator('#area-home [data-add-folder]').click();
    await page.locator('#folder-path').fill('');
    await page.keyboard.press('Enter');
    assert.equal(await page.locator('#folder-dialog').evaluate(node => node.open), true);
    assert.equal(registrationCalls, 0, 'empty form must not call registration');
    await page.getByRole('button', { name: 'Close folder instructions' }).click();
    assert.equal(await page.locator('#folder-dialog').evaluate(node => node.open), false, 'Close must work with an empty required field');
    await page.locator('#area-home [data-add-folder]').click();
    const folder = 'D:\\Existing sites\\Community notes';
    await page.locator('#folder-path').fill(folder);
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => document.querySelector('#folder-state').textContent.includes('registration unavailable'));
    assert.equal(await page.locator('#folder-path').inputValue(), folder);
    assert.equal(await page.locator('#folder-path').getAttribute('aria-invalid'), 'true');
    assert.equal(await page.locator('#folder-path').evaluate(node => node === document.activeElement), true);
    assert.equal(registeredPaths.length, 0);
    registrationAvailable = true;
    rejectRegistration = true;
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => document.querySelector('#folder-state').textContent.includes('Existing folder required'));
    assert.equal(await page.locator('#folder-state').textContent(), `Existing folder required: ${injection}`);
    assert.equal(await page.locator('#folder-state img').count(), 0);
    assert.equal(await page.locator('#folder-path').inputValue(), folder);
    assert.equal(await page.locator('#folder-path').evaluate(node => node === document.activeElement), true);
    assert.equal(await page.locator('#home-sites').getByText('Registered local site').count(), 0, 'failed registration must not fabricate a site');
    rejectRegistration = false;
    failApps = false;
    const previousReads = appsReads;
    await page.keyboard.press('Tab');
    assert.equal(await page.locator('#folder-register').evaluate(node => node === document.activeElement), true);
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => document.querySelector('#folder-state').textContent.includes('Folder registered'));
    assert.deepEqual(registeredPaths, [folder]);
    assert.deepEqual(mutations.at(-1), { path: '/_beacon/api/sites', payload: { path: folder } });
    assert.equal(appsReads > previousReads, true, 'registration must refresh the actual apps endpoint');
    assert.equal(await page.locator('#folder-path').getAttribute('aria-invalid'), null);
    assert.equal(await page.locator('#folder-path').evaluate(node => node === document.activeElement), true);
    assert.match(await page.locator('#folder-dialog').innerText(), /own or may host.*without uploading or modifying/s);
    assert.equal(await page.locator('#folder-dialog input[type="file"]').count(), 0, 'registration is a path reference, never an upload or fake picker');
    for (const scheme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: scheme });
      for (const width of [1440, 320]) {
        await page.setViewportSize({ width, height: 960 });
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
        if (process.env.BEACON_AXE) {
          await page.addScriptTag({ path: process.env.BEACON_AXE });
          assert.deepEqual(await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'] } })).violations), []);
        }
      }
    }
    await page.keyboard.press('Escape');
    assert.equal(await page.locator('#home-sites').getByRole('heading', { name: 'Registered local site' }).count(), 1);
    await page.locator('#area-home [data-add-folder]').click();
    await page.locator('#folder-open').click();
    await page.waitForFunction(() => document.querySelector('#folder-state').textContent.includes('Folder opened'));
    assert.equal(mutations.at(-1).path, '/_beacon/api/open-folder', 'working actions must use the republished handler token after registration');
    await page.keyboard.press('Escape');
    await page.locator('nav a[href="#sites"]').click();
    await page.locator('nav a[href="#sites"][aria-current="page"]').waitFor();
    assert.equal(await page.locator('#app-grid').getByRole('heading', { name: 'Registered local site' }).count(), 1);
    assert.equal(received.filter(request => !request.url.startsWith('/_beacon/api/')).every(request => !request.operator), true, 'static and site requests must not receive the operator header');
    assert.equal(received.filter(request => /^\/_beacon\/api\/(people|messages|sites)(\?|$)/.test(request.url)).every(request => request.operator === operatorNonce), true, 'all protected fetches must carry the operator capability');
    assert.equal(received.every(request => !request.url.includes(operatorNonce) && !(request.referer || '').includes(operatorNonce)), true, 'capability must never appear in a network URL or referrer');
    const publicStatus = await (await page.request.get(`${origin}/_beacon/api/status`)).json();
    assert.equal(JSON.stringify(publicStatus).includes(operatorNonce), false, 'public status must not publish the operator capability');
    await page.evaluate(async url => { await apiFetch(url, { headers: { 'X-Beacon-Operator': sessionStorage.getItem('beacon.operator') } }); }, externalURL);
    assert.equal(externalRequests.length > 0 && externalRequests.every(request => !request.operator && !request.url.includes(operatorNonce)), true, 'cross-origin API requests must strip even an explicitly supplied operator header');
    await page.evaluate(() => apiFetch('/_beacon/app.css', { headers: { 'X-Beacon-Operator': sessionStorage.getItem('beacon.operator') } }));
    assert.equal(received.at(-1).operator, undefined, 'static assets must not receive a capability through the helper');
    for (const endpoint of ['operator-redirect', 'operator-static-redirect']) {
      const previousExternal = externalRequests.length;
      const previousSite = received.filter(request => request.url === '/field-notes/').length;
      assert.equal(await page.evaluate(path => apiFetch(path).then(() => false, () => true), `/_beacon/api/${endpoint}`), true, 'operator requests must reject redirects');
      assert.equal(externalRequests.length, previousExternal, 'redirect must not forward capability externally');
      assert.equal(received.filter(request => request.url === '/field-notes/').length, previousSite, 'redirect must not forward capability to a hosted site');
    }
    const unauthenticated = await browser.newContext();
    try {
      const guest = await unauthenticated.newPage();
      guest.on('pageerror', error => errors.push(String(error)));
      await guest.goto(`${origin}/#operator=invalid`);
      assert.equal(guest.url(), `${origin}/#home`, 'malformed operator fragments must also be scrubbed');
      assert.equal(await guest.evaluate(() => sessionStorage.getItem('beacon.operator')), null);
      await guest.locator('nav a[href="#people"]').click();
      await guest.waitForFunction(() => document.querySelector('#people-state').textContent.includes('Private access unavailable'));
      assert.equal(await guest.locator('.person-row').count(), 0);
      await guest.locator('nav a[href="#messages"]').click();
      await guest.locator('#message-peer').fill(contactKey);
      await guest.locator('#conversation-form button').click();
      await guest.waitForFunction(() => document.querySelector('#conversation-state').textContent.includes('Private access unavailable'));
      assert.equal(await guest.locator('.message-row').count(), 0);
      assert.equal(await guest.locator('#message-compose').isVisible(), false);
      await guest.goto(`${origin}/?operator=${'e'.repeat(64)}#home`);
      await guest.locator('#home-sites[aria-busy="false"]').waitFor();
      assert.equal(await guest.evaluate(() => sessionStorage.getItem('beacon.operator')), null, 'query parameters must never bootstrap operator access');
      const before = registeredPaths.length;
      await guest.locator('#area-home [data-add-folder]').click();
      await guest.locator('#folder-path').fill(folder);
      await guest.keyboard.press('Enter');
      await guest.waitForFunction(() => document.querySelector('#folder-state').textContent.includes('Private operator access unavailable'));
      assert.equal(registeredPaths.length, before, 'a tokenless UI cannot register host folders');
    } finally { await unauthenticated.close(); }
    assert.deepEqual(errors, []);
    console.log('PASS shell + domain + registration browser: all previous assertions plus actual registration callback, keyboard submit/close/focus, unavailable/validation errors, path preservation, read-only ownership copy, refreshed API data in Home/Sites and accessible desktop/320px dialog');
  } finally {
    if (browser) await browser.close();
    server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
    externalServer.closeAllConnections();
    await new Promise(resolve => externalServer.close(resolve));
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
