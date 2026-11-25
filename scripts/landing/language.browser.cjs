// Runs against the actual generated pages at a GitHub Pages-style project path.
// Country responses are intercepted; these regressions send no external requests.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const http = require('node:http');
const path = require('node:path');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || require.resolve('@playwright/test', { paths: [path.join(__dirname, '../accessibility')] }));

const lookup = 'https://get.geojs.io/v1/ip/country.json';
const files = new Set(['index.html', 'en/index.html', 'bn/index.html', 'favicon.ico', 'releases.json', ...['landing.js', 'landing.css', 'anek-latin.woff2', 'favicon.svg', 'favicon.ico'].map(file => 'assets/' + file)]);

(async () => {
  const server = http.createServer(async (request, response) => {
    try {
      const url = new URL(request.url, 'http://localhost');
      let file = url.pathname.startsWith('/beacon/') ? url.pathname.slice('/beacon/'.length) : '';
      if (!file || file.endsWith('/')) file += 'index.html';
      if (!files.has(file)) { response.writeHead(404); response.end(); return; }
      const type = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.ico': 'image/vnd.microsoft.icon', '.svg': 'image/svg+xml', '.woff2': 'font/woff2', '.json': 'application/json' }[path.extname(file)];
      response.setHeader('Content-Type', type);
      response.end(await fs.readFile(path.join(__dirname, '../../docs', file)));
    } catch (error) { response.writeHead(500); response.end(error.message); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const origin = `http://127.0.0.1:${server.address().port}`;
  const browser = await chromium.launch({ headless: true, ...(process.env.BEACON_CHROMIUM ? { executablePath: process.env.BEACON_CHROMIUM } : {}) });
  try {
    const noJS = await browser.newContext({ javaScriptEnabled: false });
    const staticPage = await noJS.newPage();
    await staticPage.goto(origin + '/beacon/');
    assert.equal(await staticPage.locator('html').getAttribute('lang'), 'bn-Latn', 'the initial/no-JavaScript document must be Banglish');
    assert.ok(await staticPage.locator('noscript a[href="./en/"]').count(), 'no-JavaScript visitors need an English link');
    await noJS.close();

    const cases = [
      { name: 'BD stays Banglish despite English browser', country: 'BD', expected: 'bn' },
      { name: 'US selects English despite Dhaka and Bengali browser', country: 'US', timezoneId: 'Asia/Dhaka', locale: 'bn-BD', expected: 'en' },
      { name: 'query English wins over stored Banglish', query: '?lang=en', stored: 'bn', expected: 'en', skip: true, remembered: 'en' },
      { name: 'query Banglish wins over stored English', query: '?lang=bn', stored: 'en', expected: 'bn', skip: true, remembered: 'bn' },
      { name: 'stored English skips lookup', stored: 'en', expected: 'en', skip: true },
      { name: 'stored Banglish skips lookup', stored: 'bn', expected: 'bn', skip: true },
      { name: 'invalid query and stored values do not override lookup', query: '?lang=unknown', stored: 'invalid', country: 'BD', expected: 'bn' },
      { name: 'blocked lookup falls back to Dhaka', failure: true, timezoneId: 'Asia/Dhaka', expected: 'bn' },
      { name: 'blocked lookup falls back to Bengali browser', failure: true, locale: 'bn-BD', expected: 'bn' },
      { name: 'blocked lookup otherwise falls back to English', failure: true, expected: 'en' },
      { name: 'malformed JSON uses time-zone fallback', payload: 'not JSON', timezoneId: 'Asia/Dhaka', expected: 'bn' },
      { name: 'invalid country uses browser fallback', payload: '{"country":null}', locale: 'bn-BD', expected: 'bn' },
      { name: 'unsuccessful response uses fallback', status: 503, country: 'BD', expected: 'en' },
      { name: 'redirects do not create a second external request', redirect: true, expected: 'en' },
      { name: 'timeout falls back at 1.5 seconds', hang: true, expected: 'en' },
      { name: 'storage denial preserves explicit query', storageBlocked: true, query: '?lang=en', skip: true, expected: 'en' },
      { name: 'storage denial preserves country fallback', storageBlocked: true, failure: true, timezoneId: 'Asia/Dhaka', expected: 'bn' },
    ];
    for (const tc of cases) {
      const context = await browser.newContext({ locale: tc.locale || 'en-US', timezoneId: tc.timezoneId || 'UTC' });
      const fetches = [], outside = [], errors = [], aborts = [];
      await context.exposeBinding('observeCountryFetch', (_, observation) => fetches.push(observation));
      await context.exposeBinding('observeCountryAbort', (_, elapsed) => aborts.push(elapsed));
      await context.addInitScript(({ tc, lookup }) => {
        if (tc.storageBlocked) Object.defineProperty(window, 'localStorage', { get() { throw new DOMException('blocked', 'SecurityError'); } });
        else if (tc.stored && !sessionStorage.getItem('fixture-initialized')) {
          localStorage.setItem('beacon.lang', tc.stored);
          sessionStorage.setItem('fixture-initialized', 'true');
        }
        const original = window.fetch;
        window.fetch = (input, options) => {
          const request = new Request(input, options);
          if (request.url === lookup) {
            window.observeCountryFetch({ credentials: request.credentials, cache: request.cache, referrerPolicy: request.referrerPolicy, redirect: request.redirect });
            const started = performance.now();
            options?.signal?.addEventListener('abort', () => window.observeCountryAbort(performance.now() - started), { once: true });
          }
          return original(input, options);
        };
      }, { tc, lookup });
      await context.route('**/*', async route => {
        const request = route.request();
        if (new URL(request.url()).origin === origin) return route.continue();
        outside.push(request.url());
        assert.equal(request.url(), lookup, tc.name + ': unexpected outside request');
        const headers = await request.allHeaders();
        assert.equal(headers.referer, undefined, tc.name + ': Referer escaped');
        assert.equal(headers.cookie, undefined, tc.name + ': cookies escaped');
        if (tc.hang) return new Promise(() => {});
        if (tc.failure) return route.abort('failed');
        if (tc.redirect) return route.fulfill({ status: 302, headers: { Location: 'https://example.invalid/forbidden' } });
        return route.fulfill({ status: tc.status || 200, contentType: 'application/json', body: tc.payload || JSON.stringify({ country: tc.country || 'US' }) });
      });
      const page = await context.newPage();
      page.on('pageerror', error => errors.push(error.message));
      await page.goto(origin + '/beacon/' + (tc.query || ''));
      if (tc.expected === 'en') await page.waitForURL(origin + '/beacon/en/');
      await page.waitForLoadState('networkidle');
      assert.equal(await page.locator('html').getAttribute('lang'), tc.expected === 'bn' ? 'bn-Latn' : 'en', tc.name);
      assert.equal(outside.length, tc.skip ? 0 : 1, tc.name + ': lookup count');
      assert.equal(fetches.length, tc.skip ? 0 : 1, tc.name + ': fetch count');
      if (!tc.skip) assert.deepEqual(fetches[0], { credentials: 'omit', cache: 'no-store', referrerPolicy: 'no-referrer', redirect: 'error' }, tc.name + ': privacy options');
      if (tc.remembered) assert.equal(await page.evaluate(() => localStorage.getItem('beacon.lang')), tc.remembered, tc.name + ': choice was not remembered');
      if (tc.hang) {
        assert.equal(aborts.length, 1, 'the slow request must be cancelled');
        assert.ok(aborts[0] >= 1400 && aborts[0] < 1750, `lookup cancellation took ${aborts[0]} ms`);
      }
      assert.deepEqual(errors, [], tc.name + ': browser errors');
      assert.deepEqual(await context.cookies(), [], tc.name + ': unexpected cookies');
      console.log('PASS ' + tc.name);
      await context.close();
    }
    const context = await browser.newContext();
    const page = await context.newPage();
    let lookups = 0;
    await context.route('**/*', route => {
      if (new URL(route.request().url()).origin === origin) return route.continue();
      lookups++;
      return route.abort();
    });
    await page.goto(origin + '/beacon/?lang=bn');
    await page.locator('nav [data-language="en"]').click();
    await page.waitForURL(origin + '/beacon/en/');
    assert.equal(await page.evaluate(() => localStorage.getItem('beacon.lang')), 'en');
    await page.goto(origin + '/beacon/');
    await page.waitForURL(origin + '/beacon/en/');
    await page.locator('footer [data-language="bn"]').click();
    await page.waitForURL(origin + '/beacon/bn/');
    assert.equal(await page.evaluate(() => localStorage.getItem('beacon.lang')), 'bn');
    assert.equal(lookups, 0, 'explicit language navigation made an outside request');
    // Privacy routing is fully checked above. Chromium's intercepted ICO image
    // transport fails even when every route continues; use its native transport
    // for the separate same-origin favicon decoding proof.
    await context.unroute('**/*');
    const declaredIconURL = await page.locator('link[rel="icon"][type="image/x-icon"]').evaluate(link => link.href);
    const fallback = await page.request.get(declaredIconURL);
    assert.equal(fallback.status(), 200, 'the declared favicon URL must return an image');
    assert.match(fallback.headers()['content-type'], /icon/);
    const icon = await page.evaluate(async () => {
      const link = document.querySelector('link[rel="icon"][type="image/x-icon"]');
      const image = new Image();
      image.src = link.href;
      await image.decode();
      return { url: link.href, width: image.naturalWidth, height: image.naturalHeight };
    });
    assert.equal(new URL(icon.url).pathname, '/beacon/assets/favicon.ico');
    assert.equal(icon.width, icon.height);
    assert.ok([16, 32, 48].includes(icon.width), 'Chromium must decode a real ICO image');
    const rootIcon = await page.request.get(origin + '/beacon/favicon.ico');
    assert.equal(rootIcon.status(), 200);
    assert.deepEqual(await rootIcon.body(), await fallback.body(), 'project-root discovery must serve the same favicon');
    await context.close();
    console.log('PASS nav/footer language choices persist without lookup; SVG/ICO metadata, real browser ICO decode and project-root fallback resolve');
  } finally {
    await browser.close();
    await new Promise(resolve => server.close(resolve));
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
