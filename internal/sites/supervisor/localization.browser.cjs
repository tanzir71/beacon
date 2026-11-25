// Actual Go-rendered command-app pages; no product/sample-data API replacement.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const http = require('node:http');
const { execFileSync } = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');

(async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-status-pages-'));
  let browser;
  let server;
  try {
    execFileSync('go', ['test', '-race', './internal/sites/supervisor', '-run', '^TestLifecyclePagesUseRequestLanguageAndEscapeDiagnostics$', '-count=1'], {
      cwd: path.resolve(__dirname, '../../..'),
      env: { ...process.env, BEACON_TEST_STATUS_PAGES: directory },
      stdio: 'pipe',
    });
    execFileSync('go', ['test', '-race', './internal/sites/static', '-run', '^TestStaticGeneratedPagesKeepLanguageDataAndPathPolicy$', '-count=1'], {
      cwd: path.resolve(__dirname, '../../..'),
      env: { ...process.env, BEACON_TEST_STATIC_PAGES: directory },
      stdio: 'pipe',
    });
    execFileSync('go', ['test', '-race', './internal/sites/server', '-run', '^TestStreamAndPHPRefusalsUseRequestLanguage$', '-count=1'], {
      cwd: path.resolve(__dirname, '../../..'),
      env: { ...process.env, BEACON_TEST_PHP_PAGES: directory },
      stdio: 'pipe',
    });
    const pages = new Map();
    for (const kind of ['starting', 'runtime', 'crashed', 'directory', 'notfound', 'php']) {
      for (const language of ['en', 'bn']) {
        const name = `${kind}-${language}.html`;
        pages.set('/' + name, await fs.readFile(path.join(directory, name)));
      }
    }
    server = http.createServer((request, response) => {
      const content = pages.get(request.url);
      response.writeHead(content ? 200 : 404, { 'content-type': 'text/html; charset=utf-8' });
      response.end(content || 'fixture unavailable');
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    browser = await chromium.launch({ headless: true });
    const colors = new Set();
    const phpColors = new Set();
    for (const scheme of ['light', 'dark']) {
      const context = await browser.newContext({ viewport: { width: 320, height: 720 }, isMobile: true, colorScheme: scheme });
      const page = await context.newPage();
      for (const [name] of pages) {
        const errors = [];
        page.on('pageerror', error => errors.push(error.message));
        await page.goto(`http://127.0.0.1:${server.address().port}${name}`, { waitUntil: 'domcontentloaded' });
        const facts = await page.evaluate(() => ({
          language: document.documentElement.lang,
          heading: document.querySelector('h1').textContent,
          scripts: document.querySelectorAll('script').length,
          injected: Boolean(window.injected),
          width: innerWidth,
          scrollWidth: document.documentElement.scrollWidth,
          main: document.querySelectorAll('main').length,
          color: getComputedStyle(document.body).color,
        }));
        assert.equal(facts.language, name.includes('-bn.') ? 'bn-Latn' : 'en');
        if (!name.startsWith('/directory-') && !name.startsWith('/notfound-') && !name.startsWith('/php-')) assert.ok(facts.heading.includes('raw %v {0} <script>window.injected=true</script>'));
        if (name.startsWith('/directory-')) assert.ok((await page.locator('main').innerText()).includes('raw & %v {0} বাংলা.txt'));
        assert.equal(facts.scripts, 0);
        assert.equal(facts.injected, false);
        assert.equal(facts.main, 1);
        assert.equal(facts.width, 320, `${name} must use the mobile viewport`);
        assert.ok(facts.scrollWidth <= 320, `${name} horizontally overflows: ${facts.scrollWidth}`);
        assert.deepEqual(errors, []);
        (name.startsWith('/php-') ? phpColors : colors).add(facts.color);
        // Starting retains its real one-second refresh. Stable pages also run
        // the accessibility analysis without racing that navigation.
        if (process.env.BEACON_AXE && !name.startsWith('/starting-')) {
          await page.addScriptTag({ path: process.env.BEACON_AXE });
          const violations = await page.evaluate(async () => (await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa'] } })).violations);
          assert.deepEqual(violations.map(item => item.id), [], `${scheme} ${name} accessibility`);
        }
        if (process.env.BEACON_SCREENSHOTS) await page.screenshot({ path: path.join(process.env.BEACON_SCREENSHOTS, name.replace('.html', `-${scheme}.png`)), fullPage: true });
        page.removeAllListeners('pageerror');
      }
      await context.close();
    }
    assert.equal(colors.size, 2, 'system light/dark preferences must affect page colors');
    assert.equal(phpColors.size, 2, 'PHP page must follow system light/dark preferences');
    console.log('PASS actual Go status/static/PHP pages: both languages/themes, raw data visible and inert, 320px layout, language/landmark semantics; axe AA on stable pages; starting retains refresh');
  } finally {
    if (browser) await browser.close();
    if (server) await new Promise(resolve => server.close(resolve));
    assert.equal(path.dirname(directory), path.resolve(os.tmpdir()));
    assert.ok(path.basename(directory).startsWith('beacon-status-pages-'));
    await fs.rm(directory, { recursive: true, force: true });
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
