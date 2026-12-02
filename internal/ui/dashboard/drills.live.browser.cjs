// Actual browser -> production root -> shared policy -> real LAN delivery/report.
// The separate intercepted-read case below qualifies UI freshness handling only.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

(async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-drills-browser-'));
  let output = '', browser, exited = false;
  const child = spawn(process.env.BEACON_DRILL_BROWSER_TEST_BINARY, ['-test.run=^TestContactsBrowserApplicationFixture$', '-test.v'], {
    env: {...process.env, BEACON_CONTACTS_BROWSER_DIRECTORY: directory}, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
  });
  child.stdout.on('data', data => { output += data; }); child.stderr.on('data', data => { output += data; });
  const done = new Promise((resolve, reject) => { child.on('error', reject); child.on('exit', code => { exited = true; resolve(code); }); });
  try {
    let session; const deadline = Date.now() + 25000;
    while (!session) {
      assert.equal(exited, false, output); assert.ok(Date.now() < deadline, 'fixture startup');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    const cli = (app, ...args) => JSON.parse(execFileSync(process.env.BEACON_DRILL_COMMAND_BINARY, ['--lang', 'en', ...args, '--state', app.State], {encoding: 'utf8', windowsHide: true, timeout: 15000}));
    const read = async (app, route) => {
      const response = await fetch(app.URL + route, {headers: {'X-Beacon-Operator': app.Token, 'Accept-Language': 'en'}});
      assert.equal(response.status, 200, await response.clone().text()); return response.json();
    };
    const wait = async predicate => { const end = Date.now() + 12000; for (;;) { if (await predicate()) return; assert.ok(Date.now() < end, 'production state did not settle'); await delay(25); } };
    const original = await fs.readFile(session.a.Config);
    const sender = cli(session.a, 'people', 'identity'), recipient = cli(session.b, 'people', 'identity');
    await wait(async () => (await read(session.a, '/_beacon/api/people')).people.some(person => person.id === recipient.public_key && person.reachable));
    browser = await chromium.launch({headless: true});
    const context = await browser.newContext({viewport: {width: 320, height: 900}, isMobile: true});
    await context.addInitScript({path: process.env.BEACON_AXE});
    const page = await context.newPage(); page.setDefaultTimeout(12000);
    const requests = [], errors = [];
    page.on('request', request => requests.push(request)); page.on('pageerror', error => errors.push(String(error)));
    await page.goto(`${session.a.URL}/?lang=en#operator=${session.a.Token}`);
    await page.locator('nav a[href="#home"][aria-current]').waitFor();
    assert.equal(requests.some(request => new URL(request.url()).pathname.includes('/drill')), false, 'Home loaded drill assets or private reads');
    await page.locator('nav a[href="#network"]').click(); await page.locator('#drill-start:enabled').waitFor();
    await page.locator('#drill-duration').selectOption('300'); await page.locator('#drill-duration').focus();
    await delay(2200);
    assert.equal(await page.locator('#drill-duration').inputValue(), '300');
    assert.equal(await page.evaluate(() => document.activeElement.id), 'drill-duration');
    await page.locator('#drill-start').click();
    let job;
    await wait(async () => { job = (await read(session.a, '/_beacon/api/drill')).current; return job?.state === 'running'; });
    assert.equal(job.duration_seconds, 300);
    assert.equal((await read(session.a, '/_beacon/api/network/paths')).policy.internet_paused, true);
    assert.equal(await page.locator('#drill-start').isDisabled(), true);
    await page.reload(); await page.locator('#drill-stop').waitFor();
    assert.equal(cli(session.a, 'network', 'drill', 'status').current.id, job.id, 'refresh lost the real root operation');
    await page.locator('#drill-stop').click();
    await wait(async () => (await read(session.a, '/_beacon/api/drill')).current.state === 'canceled');
    await page.waitForFunction(() => document.querySelector('#drill-state').textContent.includes('ended early'));
    assert.equal((await read(session.a, '/_beacon/api/network/paths')).policy.internet_paused, false);
    const admitted = cli(session.a, 'network', 'drill', 'start', '--duration', '8s');
    await wait(async () => (await read(session.a, '/_beacon/api/drill')).current.state === 'running');
    await delay(1200);
    const body = 'browser drill keeps genuine LAN messages moving';
    cli(session.a, 'messages', 'send', '--to', recipient.public_key, '--body', body);
    await wait(async () => (await read(session.b, '/_beacon/api/messages?peer=' + sender.public_key)).messages.some(message => message.body === body));
    await wait(async () => (await read(session.a, '/_beacon/api/drill')).current.state === 'completed');
    const finished = await read(session.a, '/_beacon/api/drill');
    assert.equal(finished.current.id, admitted.current.id);
    assert.ok(finished.current.answered.some(item => item.target === recipient.public_key && item.answered && item.at > finished.current.started_at));
    await page.locator('#drill-report').waitFor(); await page.locator('#drill-report summary').click();
    assert.match(await page.locator('.drill-facts').textContent(), /8 seconds/);
    await page.locator('#drill-evidence code').filter({hasText: recipient.public_key}).waitFor();
    assert.deepEqual(await fs.readFile(session.a.Config), original, 'drill changed the saved config');
    // Controlled response: a stale positive countdown must expire visibly even
    // when its next status read fails. This is not a root timer/socket proof.
    let reads = 0;
    const shadow = structuredClone(finished); shadow.current.state = 'running'; shadow.current.remaining_seconds = 1;
    shadow.current.ended_at = 0; shadow.current.answered = [];
    await page.route('**/_beacon/api/drill', route => {
      if (++reads === 1) return route.fulfill({status: 200, contentType: 'application/json', body: JSON.stringify(shadow)});
      return route.fulfill({status: 503, contentType: 'text/plain', body: 'controlled status read failure'});
    });
    await page.reload();
    await page.waitForFunction(() => document.querySelector('#drill-state')?.textContent.includes('pause time has elapsed'));
    await page.waitForFunction(() => document.querySelector('#drill-state')?.textContent.includes('unavailable right now'));
    await page.unrouteAll({behavior: 'wait'});
    // A genuine authenticated WAN answer can have unknown geographic scope.
    // This intercepted response tests presentation only; routed production
    // binary/CLI delivery and drill enforcement have their separate lab proof.
    const unclassified = structuredClone(finished);
    for (const frame of [unclassified.current.before, unclassified.current.after]) {
      frame.state = 'unknown'; frame.coverage.contacts = true;
      frame.evidence.push({target: 'known-contact-with-unknown-location', source: 'contact', scope: '', transport: 'quic', answered: true, at: frame.observed_at});
    }
    unclassified.current.answered.push({target: 'known-contact-with-unknown-location', source: 'contact', scope: '', transport: 'quic', answered: true, at: unclassified.current.started_at + 1});
    await page.route('**/_beacon/api/drill', route => route.fulfill({status: 200, contentType: 'application/json', body: JSON.stringify(unclassified)}));
    await page.reload(); await page.locator('#drill-report').waitFor();
    await page.locator('#drill-report summary').click();
    await page.locator('#drill-evidence code').filter({hasText: 'known-contact-with-unknown-location'}).waitFor();
    for (const language of ['en', 'bn']) for (const theme of ['dark', 'light']) {
      await page.locator('#drill-duration').selectOption('300'); await page.locator('#drill-duration').focus();
      await page.evaluate(async ({language, theme}) => { await changeLanguage(language); document.documentElement.dataset.beaconTheme = theme; }, {language, theme});
      await page.waitForFunction(language => document.querySelector('#drill-title').textContent === (language === 'en' ? 'Practice a connection loss' : 'Connection na thakar practice'), language);
      assert.equal(await page.locator('#drill-duration').inputValue(), '300');
      assert.equal(await page.evaluate(() => document.activeElement.id), 'drill-duration');
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, `${language}/${theme} overflow`);
      const scan = await page.evaluate(async () => axe.run(document.querySelector('#network-drill'), {runOnly: {type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']}}));
      assert.deepEqual(scan.violations.map(value => ({id: value.id, targets: value.nodes.map(node => node.target)})), [], `${language}/${theme} axe`);
      if (process.env.BEACON_SCREENSHOTS) { await fs.mkdir(process.env.BEACON_SCREENSHOTS, {recursive: true}); await page.locator('#network-drill').screenshot({path: path.join(process.env.BEACON_SCREENSHOTS, `drills-${language}-${theme}.png`)}); }
    }
    const guestContext = await browser.newContext(), guest = await guestContext.newPage(), guestReads = [];
    guest.on('request', request => { if (new URL(request.url()).pathname.startsWith('/_beacon/api/drill')) guestReads.push(request.url()); });
    await guest.goto(session.a.URL + '/?lang=en#network');
    await guest.waitForFunction(() => document.querySelector('#drill-state')?.textContent.includes('control link'));
    assert.equal(await guest.locator('#drill-form').isVisible(), false); assert.deepEqual(guestReads, []);
    await guestContext.close(); assert.deepEqual(errors, []);
    console.log(JSON.stringify({browserStartStop: true, refreshRecovery: true, actualLANRecipient: true, automaticReport: true, unchangedConfig: true, controlledReadFreshness: true, axeScans: 4}));
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory, 'stop'), 'stop');
    assert.equal(await done, 0, output);
    const base = await fs.realpath(os.tmpdir()), target = await fs.realpath(directory), relative = path.relative(base, target);
    assert.ok(relative && !relative.startsWith('..') && !path.isAbsolute(relative) && path.basename(target).startsWith('beacon-drills-browser-'));
    await fs.rm(target, {recursive: true, force: true});
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
