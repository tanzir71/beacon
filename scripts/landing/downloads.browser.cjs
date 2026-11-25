// Exercises generated pages and intercepted release artifacts; publishes nothing.
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs/promises');
const http = require('node:http');
const path = require('node:path');
const os = require('node:os');
const { spawnSync } = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || require.resolve('@playwright/test', { paths: [path.join(__dirname, '../accessibility')] }));
const axePath = process.env.BEACON_AXE || require.resolve('axe-core/axe.min.js', { paths: [path.join(__dirname, '../accessibility')] });
const payload = Buffer.from('test-only release artifact\n');
const sha256 = crypto.createHash('sha256').update(payload).digest('hex');
const repository = 'https://github.com/tanzir71/beacon';
const asset = (os, arch, kind, extension) => ({ os, arch, kind, size: payload.length, sha256, url: `${repository}/releases/download/v0.1.0/` + (kind === 'installer' ? `beacon-0.1.0-${os}-${arch}-setup.exe` : `beacon_0.1.0_${os}_${arch}.${extension}`) });
const release = { version: '0.1.0', date: '2026-11-25', assets: [asset('windows', 'amd64', 'installer', 'exe'), asset('windows', 'arm64', 'archive', 'zip'), asset('linux', 'amd64', 'archive', 'tar.gz'), asset('linux', 'arm64', 'deb', 'deb'), asset('linux', 'amd64', 'rpm', 'rpm'), asset('darwin', 'arm64', 'archive', 'tar.gz')] };
const files = new Set(['index.html', 'en/index.html', 'bn/index.html', 'favicon.ico', ...['landing.js', 'landing.css', 'anek-latin.woff2', 'favicon.svg', 'favicon.ico'].map(file => 'assets/' + file)]);
let metadata = { body: 'null' };
let reads = [];

(async () => {
  const fixtureDirectory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-release-browser-'));
  let generated;
  try {
    const artifacts = path.join(fixtureDirectory, 'artifacts');
    await fs.mkdir(artifacts);
    for (const item of release.assets) await fs.writeFile(path.join(artifacts, path.basename(new URL(item.url).pathname)), payload);
    const record = path.join(fixtureDirectory, 'release.json');
    const output = path.join(fixtureDirectory, 'releases.json');
    await fs.writeFile(record, JSON.stringify({
      tag_name: 'v' + release.version, draft: false, prerelease: true,
      published_at: release.date + 'T12:00:00Z', html_url: repository + '/releases/tag/v' + release.version,
      assets: release.assets.map(item => ({ name: path.basename(new URL(item.url).pathname), state: 'uploaded', size: item.size, digest: 'sha256:' + item.sha256, browser_download_url: item.url })),
    }));
    const built = spawnSync('go', ['run', './scripts/releases', '--release', record, '--artifacts', artifacts, '--repository', repository, '--tag', 'v' + release.version, '--output', output], { cwd: path.join(__dirname, '../..'), encoding: 'utf8' });
    assert.equal(built.status, 0, built.error?.message || built.stderr);
    generated = JSON.parse(await fs.readFile(output, 'utf8'));
    assert.deepEqual(generated, { ...release, assets: [...release.assets].sort((a, b) => a.url < b.url ? -1 : a.url > b.url ? 1 : 0) });
  } finally {
    const relative = path.relative(await fs.realpath(os.tmpdir()), await fs.realpath(fixtureDirectory));
    assert.ok(relative && relative !== '..' && !relative.startsWith('..' + path.sep) && !path.isAbsolute(relative), 'fixture cleanup must stay within the temporary directory');
    await fs.rm(fixtureDirectory, { recursive: true });
  }
  const server = http.createServer(async (request, response) => {
    try {
      const pathname = new URL(request.url, 'http://localhost').pathname;
      if (pathname === '/beacon/releases.json') {
        reads.push(request.headers);
        if (metadata.hang) return;
        response.writeHead(metadata.status || 200, metadata.redirect ? { Location: 'https://example.invalid/forbidden' } : { 'Content-Type': 'application/json' });
        response.end(metadata.body);
        return;
      }
      let file = pathname.startsWith('/beacon/') ? pathname.slice(8) : '';
      if (!file || file.endsWith('/')) file += 'index.html';
      if (!files.has(file)) { response.writeHead(404); response.end(); return; }
      response.setHeader('Content-Type', { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.woff2': 'font/woff2', '.ico': 'image/vnd.microsoft.icon', '.svg': 'image/svg+xml' }[path.extname(file)]);
      response.end(await fs.readFile(path.join(__dirname, '../../docs', file)));
    } catch (error) { response.writeHead(500); response.end(error.message); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const origin = `http://127.0.0.1:${server.address().port}`;
  const browser = await chromium.launch({ headless: true, ...(process.env.BEACON_CHROMIUM ? { executablePath: process.env.BEACON_CHROMIUM } : {}) });
  const open = async ({ locale = 'en', platform = 'Win32', userAgent = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)', mobile = false, noJS = false, width = mobile ? 390 : 1280 } = {}) => {
    reads = [];
    const errors = [], outside = [], fetches = [], shares = [], copies = [];
    const context = await browser.newContext({ javaScriptEnabled: !noJS, userAgent, viewport: { width, height: 844 }, isMobile: mobile, hasTouch: mobile, colorScheme: 'dark' });
    await context.exposeBinding('observeMetadataFetch', (_, value) => fetches.push(value));
    await context.exposeBinding('observeShare', (_, value) => shares.push(value));
    await context.exposeBinding('observeCopy', (_, value) => copies.push(value));
    await context.addInitScript(({ platform, mobile }) => {
      Object.defineProperty(navigator, 'platform', { get: () => platform });
      Object.defineProperty(navigator, 'userAgentData', { get: () => undefined });
      Object.defineProperty(navigator, 'share', { configurable: true, value: value => window.observeShare(value) });
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: value => window.observeCopy(value) } });
      const original = window.fetch;
      window.fetch = (input, options) => {
        const request = new Request(input, options);
        if (request.url.endsWith('/releases.json')) window.observeMetadataFetch({ url: request.url, credentials: request.credentials, redirect: request.redirect });
        return original(input, options);
      };
    }, { platform, mobile });
    await context.route('**/*', route => {
      const url = route.request().url();
      if (new URL(url).origin === origin) return route.continue();
      outside.push(url);
      if (release.assets.some(item => item.url === url)) return route.fulfill({ status: 200, body: payload, headers: { 'Content-Type': 'application/octet-stream', 'Content-Disposition': 'attachment; filename="beacon-fixture.exe"' } });
      return route.abort();
    });
    const page = await context.newPage();
    page.on('pageerror', error => errors.push(error.message));
    await page.goto(`${origin}/beacon/${locale}/`);
    if (!noJS) await page.waitForFunction(() => !document.querySelector('[data-downloads]')?.hasAttribute('aria-busy'));
    await page.waitForLoadState('networkidle');
    return { page, context, errors, outside, fetches, shares, copies };
  };
  const audit = async (page, name) => {
    const ledger = JSON.parse(await fs.readFile(path.join(__dirname, '../../docs/status.json'), 'utf8'));
    const features = page.locator('[data-feature]');
    assert.ok(await features.count() >= 9, 'advertised features must have explicit honesty markers');
    for (const feature of await features.all()) {
      const id = await feature.getAttribute('data-feature');
      assert.ok(ledger.features.includes(id), 'unknown advertised feature ' + id);
      if (!ledger.shipped.includes(id) && await feature.isVisible()) {
        const coming = feature.locator('[data-coming]');
        assert.equal(await coming.isVisible(), true, id + ' needs a computed-visible Coming label');
        assert.match(await coming.textContent(), /\S/);
      }
    }
    await page.addScriptTag({ path: axePath });
    for (const theme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: theme });
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false, name + ': overflow in ' + theme);
      const violations = await page.evaluate(async () => (await window.axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'] } })).violations.map(item => ({ id: item.id, targets: item.nodes.map(node => node.target) })));
      assert.deepEqual(violations, [], name + ': axe AA in ' + theme);
    }
  };
  try {
    const emptyCases = [
      ['empty JSON', { body: 'null' }], ['empty file', { body: '' }], ['empty object', { body: '{}' }],
      ['empty assets', { body: JSON.stringify({ version: null, date: null, assets: [] }) }],
      ['missing metadata', { status: 404, body: '' }], ['server failure', { status: 503, body: '' }],
      ['malformed JSON', { body: '{' }], ['oversized metadata', { body: ' '.repeat(128 * 1024 + 1) }],
      ['redirect', { status: 302, redirect: true }], ['timeout', { hang: true }],
    ];
    for (const [name, input] of emptyCases) {
      metadata = input;
      const result = await open();
      const primary = result.page.locator('[data-download-primary]');
      assert.equal(await primary.count(), 1, name + ': missing explicit disabled download control');
      assert.equal(await primary.isDisabled(), true, name + ': invented download');
      assert.match(await primary.textContent(), /Coming soon/);
      assert.equal(await result.page.locator('a[data-release-asset]').count(), 0, name + ': dead asset link');
      assert.equal(reads.length, 1, name + ': same-origin manifest was not read exactly once');
      assert.deepEqual(result.fetches, [{ url: origin + '/beacon/releases.json', credentials: 'omit', redirect: 'error' }]);
      assert.deepEqual(result.outside, [], name + ': outside request');
      assert.deepEqual(result.errors, [], name + ': browser error');
      await result.context.close();
      console.log('PASS downloads remain inactive for ' + name);
    }
    for (const [name, mutate] of [
      ['wrong host', item => { item.url = item.url.replace('github.com', 'example.invalid'); }],
      ['another repository', item => { item.url = item.url.replace('/tanzir71/beacon/', '/other/project/'); }],
      ['latest alias', item => { item.url = item.url.replace('/download/v0.1.0/', '/latest/download/'); }],
      ['mismatched tag', item => { item.url = item.url.replace('/v0.1.0/', '/v9.0.0/'); }],
      ['URL credentials', item => { item.url = item.url.replace('https://', 'https://user:secret@'); }],
      ['URL query', item => { item.url += '?token=untrusted'; }],
      ['bad checksum', item => { item.sha256 = 'not a checksum'; }],
      ['bad size', item => { item.size = -1; }],
      ['unknown architecture', item => { item.arch = 'unknown'; }],
      ['mislabeled architecture', item => { item.arch = 'arm64'; }],
      ['mismatched kind', item => { item.kind = 'archive'; }],
    ]) {
      const invalid = structuredClone(release);
      mutate(invalid.assets[0]);
      metadata = { body: JSON.stringify(invalid) };
      const result = await open();
      assert.equal(await result.page.locator('a[data-release-asset]').count(), 0, name + ': invalid manifest partially advertised');
      assert.equal(await result.page.locator('[data-download-primary]').isDisabled(), true, name);
      assert.deepEqual(result.outside, []);
      assert.deepEqual(result.errors, []);
      await result.context.close();
      console.log('PASS rejected release metadata: ' + name);
    }
    for (const [name, mutate] of [
      ['invalid version', value => { value.version = '<script>invalid</script>'; }],
      ['invalid date', value => { value.date = '2026-02-30'; }],
      ['duplicate asset', value => { value.assets.push(value.assets[0]); }],
      ['too many assets', value => { value.assets = Array.from({ length: 33 }, () => value.assets[0]); }],
    ]) {
      const invalid = structuredClone(release);
      mutate(invalid);
      metadata = { body: JSON.stringify(invalid) };
      const result = await open();
      assert.equal(await result.page.locator('a[data-release-asset]').count(), 0, name);
      assert.equal(await result.page.locator('[data-download-primary]').isDisabled(), true, name);
      assert.deepEqual(result.errors, []);
      await result.context.close();
      console.log('PASS rejected release metadata: ' + name);
    }
    metadata = { body: JSON.stringify(generated) };
    for (const tc of [{ platform: 'Win32', label: 'Windows', os: 'windows' }, { platform: 'Linux x86_64', label: 'Linux', os: 'linux' }, { platform: 'MacIntel', label: 'macOS', os: 'darwin' }]) {
      const result = await open(tc);
      const primary = result.page.locator('[data-download-primary]');
      assert.equal(await primary.textContent(), 'Download for ' + tc.label);
      assert.equal(await primary.getAttribute('href'), '#download-' + tc.os);
      assert.equal(await result.page.locator('a[data-release-asset]').count(), release.assets.length);
      assert.match(await result.page.locator('[data-preview-notice]').textContent(), /feature labels/, 'a published build must keep the honest feature-status explanation');
      for (const item of release.assets) {
        const row = result.page.locator('[data-release-row]').filter({ has: result.page.locator(`a[href="${item.url}"]`) });
        assert.equal(await row.count(), 1);
        assert.ok((await row.textContent()).includes(item.sha256), 'published checksum missing');
        assert.ok((await row.textContent()).includes(String(item.size)), 'asset size missing');
        assert.equal(await row.locator('a').getAttribute('href'), item.url);
      }
      assert.deepEqual(result.outside, [], 'page automatically contacted an artifact host');
      assert.deepEqual(result.errors, []);
      await audit(result.page, tc.label);
      if (tc.os === 'windows') {
        const downloaded = result.page.waitForEvent('download');
        await result.page.locator(`a[href="${release.assets[0].url}"]`).click();
        const file = await downloaded;
        assert.equal(crypto.createHash('sha256').update(await fs.readFile(await file.path())).digest('hex'), sha256, 'downloaded fixture did not match the displayed checksum');
        assert.equal(result.outside.length, 1);
      }
      await result.context.close();
      console.log('PASS release options and checksums for ' + tc.label);
    }
    const bn = await open({ locale: 'bn', width: 320 });
    assert.equal(await bn.page.locator('[data-download-primary]').textContent(), 'Windows er jonno download');
    await audit(bn.page, 'Banglish 320px');
    await bn.context.close();
    metadata = { body: JSON.stringify({ ...release, assets: release.assets.filter(item => item.os === 'linux') }) };
    const missingPlatform = await open();
    assert.equal(await missingPlatform.page.locator('[data-download-primary]').isDisabled(), true, 'missing Windows builds must not point to another OS');
    assert.equal(await missingPlatform.page.locator('a[data-release-asset]').count(), 3);
    await missingPlatform.context.close();
    metadata = { body: JSON.stringify(release) };
    const phone = await open({ platform: 'Linux armv8l', userAgent: 'Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/131.0.0.0 Mobile Safari/537.36', mobile: true, width: 320 });
    assert.equal(await phone.page.locator('[data-download-primary]').isVisible(), false, 'Android must not select the Linux binary');
    const share = phone.page.locator('[data-share]');
    assert.equal(await share.isVisible(), true);
    await share.click();
    assert.equal(phone.shares.length, 1);
    assert.equal(phone.shares[0].url, origin + '/beacon/en/');
    await phone.page.evaluate(() => Object.defineProperty(navigator, 'share', { value: undefined }));
    await share.click();
    assert.deepEqual(phone.copies, [origin + '/beacon/en/']);
    await audit(phone.page, 'English phone 320px');
    await phone.context.close();
    console.log('PASS phone share and clipboard fallback without a Linux install action');
    const noJS = await open({ noJS: true });
    assert.equal(await noJS.page.locator('[data-download-primary]').isDisabled(), true);
    assert.equal(await noJS.page.locator('a[data-release-asset]').count(), 0);
    assert.equal(await noJS.page.locator('[data-downloads]').getAttribute('aria-busy'), null, 'static fallback must not stay busy for assistive technology');
    assert.equal(reads.length, 0);
    await noJS.context.close();
    console.log('PASS no-JavaScript document invents no release');
  } finally {
    await browser.close();
    server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
