// Actual owner QR -> independent decoder -> phone chat at 390x844.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn,execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve,ms));
(async () => {
  assert.ok(process.env.BEACON_PHONE_BROWSER_TEST_BINARY);
  assert.ok(process.env.BEACON_QR_READER_PATH);
  const directory = await fs.mkdtemp(path.join(os.tmpdir(),'beacon-phone-smoke-'));
  let browser,output = '',exited = false;
  const child = spawn(process.env.BEACON_PHONE_BROWSER_TEST_BINARY,['-test.run=^TestPhoneBrowserApplicationFixture$','-test.v'],{env:{...process.env,BEACON_PHONE_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',chunk => {output += chunk;});child.stderr.on('data',chunk => {output += chunk;});
  const done = new Promise((resolve,reject) => {child.on('error',reject);child.on('exit',code => {exited = true;resolve(code);});});
  try {
    let app;const deadline = Date.now()+25000;
    while (!app) {
      assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'fixture did not start');
      try {app = JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'));}
      catch(error) {if(error.code !== 'ENOENT') throw error;await delay(20);}
    }
    browser = await chromium.launch({headless:true});
    const owner = await browser.newPage({viewport:{width:1280,height:900},colorScheme:'dark'});
    await owner.goto(`${app.URL}/?lang=en#operator=${app.Token}`);
    await owner.locator('nav a[href="#people"]').click();
    await owner.locator('#phone-invite-create').click();
    await owner.waitForFunction(() => document.querySelector('#contact-invite-text').value.includes('/_beacon/phone/#join='));
    const image = await owner.locator('#contact-invite-qr').getAttribute('src');
    assert.ok(image.startsWith('data:image/png;base64,'));
    const qr = path.join(directory,'phone.png');
    await fs.writeFile(qr,Buffer.from(image.split(',')[1],'base64'));
    const address = execFileSync('python',['-c','import sys; sys.path.insert(0,sys.argv[1]); import zxingcpp; from PIL import Image; values=zxingcpp.read_barcodes(Image.open(sys.argv[2])); assert len(values)==1; sys.stdout.write(values[0].text)',process.env.BEACON_QR_READER_PATH,qr],{encoding:'utf8',windowsHide:true,timeout:15000});
    assert.equal(address,await owner.locator('#contact-invite-text').inputValue());
    const context = await browser.newContext({viewport:{width:390,height:844},colorScheme:'dark',isMobile:true,hasTouch:true});
    const page = await context.newPage();
    const errors = [],requests = [];
    page.on('pageerror',error => errors.push(String(error)));page.on('request',request => requests.push(request));
    await page.goto(address);
    await page.locator('#phone-start').waitFor({state:'visible'});
    await page.locator('#phone-name').fill('Phone browser guest');
    await page.waitForFunction(() => !document.querySelector('#phone-start').disabled);
    assert.match(await page.locator('#phone-disclosure').textContent(),/person who runs this computer can read your messages/);
    assert.equal(await page.evaluate(() => location.hash),'');
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),true);
    if (process.env.BEACON_SCREENSHOT) await page.screenshot({path:process.env.BEACON_SCREENSHOT.replace(/\.png$/,'-join.png'),fullPage:true});
    await page.locator('#phone-start').click();
    await page.locator('#phone-joined').waitFor({state:'visible'});
    assert.equal(await page.locator('#phone-identity').textContent(),'Joined as Phone browser guest');
    const publicKey = await page.locator('#phone-key').textContent();assert.match(publicKey,/^[a-f0-9]{64}$/);
    const cookies = await context.cookies();const guest = cookies.find(cookie => cookie.name === 'beacon_phone');
    assert.ok(guest?.httpOnly);assert.equal(guest.sameSite,'Strict');assert.equal(guest.secure,false);
    assert.equal(cookies.some(cookie => cookie.name === 'beacon_session'),false);
    assert.equal(await page.evaluate(() => document.cookie.includes('beacon_phone')),false);
    await page.reload();await page.locator('#phone-joined').waitFor({state:'visible'});
    assert.equal(await page.locator('#phone-key').textContent(),publicKey);
    await page.locator('#phone-people button').first().click();
    await page.locator('#phone-body').fill('Hello from the phone browser');
    await page.locator('#phone-send').click();
    await page.waitForFunction(() => [...document.querySelectorAll('.phone-message.own')].some(row => row.textContent.includes('Hello from the phone browser') && row.textContent.includes('Delivered')));
    await owner.locator(`[data-phone="${publicKey}"] button`).click();
    await owner.locator('#message-list .message-body').filter({hasText:'Hello from the phone browser'}).waitFor();
    await owner.locator('#message-body').fill('The computer sees your message');
    await owner.locator('#message-send').click();
    await page.locator('.phone-bubble').filter({hasText:'The computer sees your message'}).waitFor();
    await page.locator('#phone-back').click();
    const remotePeer = page.locator('#phone-people button[data-peer="'+app.RemoteKey+'"]');
    await remotePeer.waitFor();
    assert.equal((await remotePeer.textContent()).includes('Private remote name stays private'),false);
    await remotePeer.click();
    await page.locator('#phone-body').fill('Hello from a phone on another computer');
    await page.locator('#phone-send').click();
    await page.waitForFunction(() => [...document.querySelectorAll('.phone-message.own')].some(row => row.textContent.includes('Hello from a phone on another computer') && row.textContent.includes('Delivered') && row.textContent.includes('Beacon network')));
    const remoteOwner = await browser.newPage({viewport:{width:1280,height:900},colorScheme:'dark'});
    await remoteOwner.goto(app.Remote.URL+'/?lang=en#operator='+app.Remote.Token);
    await remoteOwner.locator('nav a[href="#messages"]').click();
    await remoteOwner.locator('#message-peer').fill(publicKey);
    await remoteOwner.locator('#conversation-form button').click();
    await remoteOwner.locator('#message-list .message-body').filter({hasText:'Hello from a phone on another computer'}).waitFor();
    await remoteOwner.locator('#message-body').fill('Reply from the remote computer');
    await remoteOwner.locator('#message-send').click();
    await page.locator('.phone-bubble').filter({hasText:'Reply from the remote computer'}).waitFor();
    await page.evaluate(() => document.fonts.ready);
    assert.equal(await page.evaluate(() => document.fonts.check('15px "Anek Latin"')),true,'bundled phone font did not load');
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),true);
    if (process.env.BEACON_SCREENSHOT) await page.screenshot({path:process.env.BEACON_SCREENSHOT,fullPage:true});
    assert.equal(await page.evaluate(async () => navigator.serviceWorker ? (await navigator.serviceWorker.getRegistrations()).length : 0),0);
    assert.equal(await page.locator('link[rel="manifest"]').count(),0);
    const origin = new URL(address).origin;
    for (const request of requests) {
      assert.equal(new URL(request.url()).origin,origin,'external phone request');
      assert.equal(request.url().includes('#join='),false,'token in request URL');
      assert.equal(request.headers()['x-beacon-operator'],undefined,'operator capability reached phone');
    }
    await page.locator('#phone-account').click();await page.locator('#phone-leave').click();await page.locator('#phone-join').waitFor({state:'visible'});
    assert.equal((await context.cookies()).some(cookie => cookie.name === 'beacon_phone'),false);
    assert.deepEqual(errors,[]);
    console.log('phone smoke: independent QR, local GP-3, fresh connected remote peer, remote computer sees phone author and replies, delivered/Beacon evidence, private names withheld, reload/logout, bundled font, no worker/install/external requests, 390x844/dark');
  } finally {
    if (browser) await browser.close();
    await fs.writeFile(path.join(directory,'stop'),'stop');
    const code = await Promise.race([done,delay(10000).then(() => {throw new Error('fixture did not stop');})]);assert.equal(code,0,output);
    assert.ok(directory.startsWith(path.join(os.tmpdir(),'beacon-phone-smoke-')));await fs.rm(directory,{recursive:true,force:true});
  }
})().catch(error => {console.error(error);process.exitCode = 1;});
