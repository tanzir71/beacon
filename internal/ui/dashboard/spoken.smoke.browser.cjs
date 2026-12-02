// One actual three-app PAKE flow at 320px/dark. No remote endpoint or fake API.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  assert.ok(process.env.BEACON_SPOKEN_BROWSER_TEST_BINARY);
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-spoken-smoke-'));
  let browser, output = '', exited = false;
  const child = spawn(process.env.BEACON_SPOKEN_BROWSER_TEST_BINARY, ['-test.run=^TestSpokenBrowserApplicationFixture$', '-test.v'], {env:{...process.env,BEACON_SPOKEN_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data', chunk => {output += chunk;});
  child.stderr.on('data', chunk => {output += chunk;});
  const done = new Promise((resolve, reject) => {child.on('error',reject);child.on('exit',code => {exited = true;resolve(code);});});
  try {
    let session;
    const deadline = Date.now() + 25000;
    while (!session) {
      assert.equal(exited,false,output);
      assert.ok(Date.now()<deadline,'fixture did not start');
      try {session = JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'));}
      catch (error) {if(error.code !== 'ENOENT') throw error;await delay(20);}
    }
    browser = await chromium.launch({headless:true});
    const context = await browser.newContext({viewport:{width:320,height:900},colorScheme:'dark'});
    const a = await context.newPage(), b = await context.newPage();
    const errors = [];
    for (const [page,app] of [[a,session.a],[b,session.b]]) {
      page.on('pageerror',error => errors.push(String(error)));
      await page.goto(`${app.URL}/?lang=en#operator=${app.Token}`);
      await page.locator('nav a[href="#people"]').click();
      await page.locator('#contact-spoken-load').click();
      await page.waitForFunction(key => [...document.querySelector('#contact-spoken-lighthouse').options].some(option => option.value === key),session.lighthouse);
      await page.locator('#contact-spoken-lighthouse').selectOption(session.lighthouse);
    }
    const offerResponse = a.waitForResponse(response => response.url().endsWith('/contacts/spoken/offer'));
    await a.locator('#contact-spoken-offer').click();
    const offered = await offerResponse;
    assert.equal(offered.status(),200,await offered.text());
    await a.waitForFunction(() => /^[a-z]+ [a-z]+ [a-z]+$/.test(document.querySelector('#contact-invite-text').value));
    const words = await a.locator('#contact-invite-text').inputValue();
    assert.equal(await a.locator('#contact-invite-qr').isVisible(),false);
    await b.locator('#contact-spoken-words').fill(words);
    await b.locator('#contact-spoken-name').fill('Spoken browser friend');
    await b.locator('#contact-spoken-join').click();
    await b.locator('#contacts-list .person-row').filter({hasText:'Spoken browser friend'}).waitFor();
    const friend = b.locator('#contacts-list .person-row').filter({hasText:'Spoken browser friend'});
    assert.match(await friend.locator('.contact-trust').textContent(),/Safety number not compared/i);
    assert.equal(await b.locator('#contact-spoken-words').inputValue(),'');
    for (const page of [a,b]) {
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),true,'horizontal overflow');
    }
    assert.deepEqual(errors,[]);
    if (process.env.BEACON_SCREENSHOT) await b.locator('section[aria-labelledby="contact-spoken-title"]').screenshot({path:process.env.BEACON_SCREENSHOT});
    console.log('spoken People smoke: actual PAKE acceptance, unverified contact, 320px/dark, no overflow or page errors');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory,'stop'),'stop');
    const code = await Promise.race([done,delay(10000).then(() => {throw new Error('fixture did not stop');})]);
    assert.equal(code,0,output);
    assert.ok(directory.startsWith(path.join(os.tmpdir(),'beacon-spoken-smoke-')));
    await fs.rm(directory,{recursive:true,force:true});
  }
})().catch(error => {console.error(error);process.exitCode = 1;});
