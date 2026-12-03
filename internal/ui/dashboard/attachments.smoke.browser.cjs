// One real-main browser flow; no fixture API or replacement file transport.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-attachment-smoke-'));
  let browser, output = '', exited = false;
  const child = spawn(process.env.BEACON_DELIVERY_TEST_BINARY, ['-test.run=^TestContactsBrowserApplicationFixture$', '-test.v'], {env:{...process.env, BEACON_CONTACTS_BROWSER_DIRECTORY:directory}, windowsHide:true, stdio:['ignore','pipe','pipe']});
  child.stdout.on('data', data => { output += data; }); child.stderr.on('data', data => { output += data; });
  const done = new Promise((resolve, reject) => { child.on('error', reject); child.on('exit', code => { exited = true; resolve(code); }); });
  try {
    let session; const ready = Date.now() + 25000;
    while (!session) {
      assert.equal(exited, false, output); assert.ok(Date.now() < ready, 'actual mains did not start');
      try { session = JSON.parse(await fs.readFile(path.join(directory, 'session.json'), 'utf8')); }
      catch (error) { if (error.code !== 'ENOENT') throw error; await delay(20); }
    }
    const cli = (app, ...args) => JSON.parse(execFileSync(process.env.BEACON_DELIVERY_COMMAND_BINARY, ['--lang','en',...args,'--state',app.State], {encoding:'utf8', windowsHide:true, timeout:15000}));
    const a = cli(session.a,'people','identity'), b = cli(session.b,'people','identity');
    for (const [from, to] of [[session.a,session.b],[session.b,session.a]]) cli(from,'people','accept','--invite',cli(to,'people','invite').text,'--name','Attachment smoke');
    const connected = Date.now() + 10000;
    while (!cli(session.a,'people','list').people.some(person => person.id === b.public_key && person.reachable)) { assert.ok(Date.now() < connected, 'signed connection unavailable'); await delay(40); }
    const status = async app => (await fetch(app.URL+'/_beacon/api/attachments', {headers:{'X-Beacon-Operator':app.Token}})).json();
    assert.equal((await fetch(session.b.URL+'/_beacon/api/attachments')).status, 403, 'file facts leaked without operator authority');
    browser = await chromium.launch({headless:true});
    const context = await browser.newContext({viewport:{width:320,height:900}, acceptDownloads:true, colorScheme:'dark'});
    const page = await context.newPage(), other = await context.newPage(), errors = [];
    for (const tab of [page,other]) { tab.setDefaultTimeout(15000); tab.on('pageerror', error => errors.push(String(error))); }
    const conversation = async (tab, app, peer) => {
      await tab.goto(`${app.URL}/?lang=en#operator=${app.Token}`); await tab.locator('nav a[href="#messages"]').click();
      await tab.locator('#message-peer').fill(peer); await tab.locator('#conversation-form').evaluate(form => form.requestSubmit());
      await tab.locator('#message-compose').waitFor(); await tab.waitForFunction(() => !document.querySelector('#message-files').disabled);
    };
    await conversation(page,session.a,b.public_key);
    const bytes = Buffer.alloc(70031); for (let i=0;i<bytes.length;i++) bytes[i]=(i*13+Math.floor(i/16384))%256;
    const name = 'proof-π.bin';
    await page.locator('#message-files').setInputFiles({name,mimeType:'application/octet-stream',buffer:bytes});
    assert.ok((await page.locator('#attachment-picked').innerText()).includes(name));
    await page.locator('#message-send').click();
    await page.waitForFunction(() => document.querySelector('#message-body').value === '' && document.querySelectorAll('.message-files button').length === 1 && !document.querySelector('#message-send').disabled);
    const received = Date.now() + 10000; let message;
    while (!message) {
      const messages = cli(session.b,'messages','list','--peer',a.public_key).messages;
      if (messages.length === 1 && messages[0].attachments?.[0]?.name === name) message = messages[0];
      assert.ok(Date.now() < received, 'native attachment reference did not arrive'); if (!message) await delay(30);
    }
    assert.equal(message.body,''); assert.equal(message.attachments[0].size,bytes.length);
    await conversation(other,session.b,a.public_key);
    const downloaded = other.waitForEvent('download'); await other.locator('.message-files button').click();
    const download = await downloaded, filename = await download.path();
    assert.equal(download.suggestedFilename(),name); assert.deepEqual(await fs.readFile(filename),bytes);
    const cliFile = cli(session.b,'messages','files','read',message.id,message.attachments[0].id);
    assert.equal(cliFile.name,name); assert.deepEqual(Buffer.from(cliFile.data,'base64'),bytes);
    assert.equal((await status(session.b)).bytes,bytes.length);
    assert.equal(await other.evaluate(() => document.documentElement.scrollWidth > innerWidth),false,'320px overflow');
    if (process.env.BEACON_SCREENSHOTS) { await fs.mkdir(process.env.BEACON_SCREENSHOTS,{recursive:true}); await other.screenshot({path:path.join(process.env.BEACON_SCREENSHOTS,'attachments-320.png'),fullPage:true}); }
    await other.locator('#attachment-clear-confirm').check(); await other.locator('#attachment-clear').click();
    const cleared = Date.now() + 5000;
    while ((await status(session.b)).files !== 0) { assert.ok(Date.now() < cleared,'file quota was not reclaimed'); await delay(30); }
    assert.equal((await status(session.b)).job,undefined,'cleared files still shown ready');
    assert.equal(cli(session.b,'messages','list','--peer',a.public_key).messages.length,1,'cleanup deleted the chat');
    assert.equal((await status(session.a)).bytes,bytes.length,'recipient cleanup removed the sender copy');
    assert.deepEqual(errors,[]);
    console.log('PASS actual-main file-only upload/send, private status, native receive job, exact browser and CLI file bytes/name, 320px layout and confirmed quota cleanup with chat preserved');
  } finally {
    if (browser) await browser.close(); await fs.writeFile(path.join(directory,'stop'),'stop');
    assert.equal(await done,0,output);
    assert.equal(path.dirname(directory),path.resolve(os.tmpdir())); assert.ok(path.basename(directory).startsWith('beacon-attachment-smoke-'));
    await fs.rm(directory,{recursive:true,force:true});
  }
})().catch(error => { console.error(error); process.exitCode=1; });
