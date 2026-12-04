// Focused smoke: actual command-owned signatures/store/API, one browser flow.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-seed-reach-'));
  let output = '', browser, exited = false;
  const child = spawn(process.env.BEACON_SEEDS_BROWSER_TEST_BINARY, ['-test.run=^TestContactsBrowserApplicationFixture$', '-test.v'], {
    env: {...process.env, BEACON_CONTACTS_BROWSER_DIRECTORY: directory}, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
  });
  child.stdout.on('data', data => { output += data; }); child.stderr.on('data', data => { output += data; });
  const done = new Promise((resolve, reject) => { child.on('error', reject); child.on('exit', code => { exited = true; resolve(code); }); });
  try {
    let session;
    const deadline = Date.now() + 25000;
    while (!session) {
      assert.equal(exited, false, output); assert.ok(Date.now() < deadline, 'fixture startup');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    const cli = (app, ...args) => JSON.parse(execFileSync(process.env.BEACON_SEEDS_COMMAND_BINARY, ['--lang', 'en', ...args, '--state', app.State], {encoding: 'utf8', windowsHide: true, timeout: 15000}));
    const explicitLists = app => {
      const lists = cli(app, 'network', 'seeds', 'list').lists, included = lists.filter(value => value.included);
      assert.equal(included.length, 1, 'compiled default disappeared'); assert.equal(included[0].enabled, false, 'fixture default was re-enabled');
      return lists.filter(value => !value.included);
    };
    cli(session.a, 'network', 'paths', '--mode', 'internet');
    const readyUntil = Date.now() + 10000;
    for (;;) {
      try { if (!cli(session.a, 'network', 'paths').lan.running) { cli(session.a, 'network', 'seeds', 'list'); break; } }
      catch (error) { if (!String(error.stderr).includes('503')) throw error; }
      assert.ok(Date.now() < readyUntil, 'seed owner readiness'); await delay(30);
    }
    const target = cli(session.b, 'people', 'identity'), now = Math.floor(Date.now() / 1000);
    const manifest = {version: 3, id: 'reach-review', name: 'Reviewed reach', issued_at: now, expires_at: now + 3600, reach_from: ['198.51.100.0/24'], entries: [{public_key: target.public_key, peer_id: target.peer_id, addresses: [`/ip4/127.0.0.1/tcp/1/p2p/${target.peer_id}`], network_bucket: '', roles: ['observation'], reach_scope: 'abroad'}]};
    const manifestPath = path.join(directory, 'manifest.json');
    await fs.writeFile(manifestPath, JSON.stringify(manifest));
    const bundle = cli(session.a, 'network', 'seeds', 'sign', manifestPath);
    const bundlePath = path.join(directory, 'bundle.json'); await fs.writeFile(bundlePath, JSON.stringify(bundle));
    const expected = cli(session.a, 'network', 'seeds', 'review', bundlePath);
    browser = await chromium.launch({headless: true});
    const page = await browser.newPage({viewport: {width: 320, height: 900}}); page.setDefaultTimeout(10000);
    const errors = []; page.on('pageerror', error => errors.push(String(error)));
    await page.goto(`${session.a.URL}/?lang=en#operator=${session.a.Token}`);
    await page.locator('nav a[href="#network"]').click();
    await page.locator('#seed-input').fill(JSON.stringify(bundle));
    await page.locator('#seed-review-button').click();
    await page.waitForFunction(() => !document.querySelector('#seed-confirm').disabled);
    assert.equal(await page.locator('#seed-review .seed-reach-from code').innerText(), '198.51.100.0/24');
    assert.equal(await page.locator('#seed-review .seed-reach-scope').innerText(), 'Claimed reach: outside my country');
    assert.equal(explicitLists(session.a).length, 0, 'review silently approved a list');
    await page.locator('#seed-confirm').check(); await page.locator('#seed-import').click();
    const cardSelector = `#seed-lists article[data-key="${expected.key}"]`, card = page.locator(cardSelector);
    await card.waitFor();
    await card.locator('details').evaluate(node => { node.open = true; });
    assert.equal(await card.locator('.seed-reach-from code').innerText(), '198.51.100.0/24');
    assert.equal(await card.locator('.seed-reach-scope').innerText(), 'Claimed reach: outside my country');
    const stored = explicitLists(session.a)[0];
    assert.deepEqual(stored.reach_from, manifest.reach_from); assert.equal(stored.entries[0].reach_scope, 'abroad');
    await page.locator('#language-toggle').click();
    await page.waitForFunction(selector => document.querySelector(`${selector} .seed-reach-scope`)?.textContent === 'Reach-er dabi: amar desher baire', cardSelector);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, '320px overflow');
    assert.deepEqual(errors, []);
    console.log('PASS signed v3 topology visible before consent and after import, actual private API/CLI store, English/Banglish, 320px');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    assert.equal(await done, 0, output);
    assert.equal(path.dirname(directory), path.resolve(os.tmpdir())); assert.ok(path.basename(directory).startsWith('beacon-seed-reach-'));
    await fs.rm(directory, {recursive: true, force: true});
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
