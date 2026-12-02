// Actual two-node QR PNG -> independent decoder -> People -> private persisted trust.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn,execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve,ms));
(async () => {
  assert.ok(process.env.BEACON_CONTACTS_BROWSER_TEST_BINARY);
  assert.ok(process.env.BEACON_CONTACTS_COMMAND_BINARY);
  assert.ok(process.env.BEACON_AXE);
  assert.ok(process.env.BEACON_QR_READER_PATH);
  const directory = await fs.mkdtemp(path.join(os.tmpdir(),'beacon-contacts-browser-'));
  let browser, output = '', exited = false;
  const child = spawn(process.env.BEACON_CONTACTS_BROWSER_TEST_BINARY,['-test.run=^TestContactsBrowserApplicationFixture$','-test.v'],{env:{...process.env,BEACON_CONTACTS_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',chunk=>{output+=chunk;});
  child.stderr.on('data',chunk=>{output+=chunk;});
  const done = new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code);});});
  try {
    let session;
    const deadline = Date.now()+25000;
    while(!session){
      assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'fixture did not start');
      try {session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'));}
      catch(error){if(error.code!=='ENOENT')throw error;await delay(20);}
    }
    const cli=(app,area,...args)=>JSON.parse(execFileSync(process.env.BEACON_CONTACTS_COMMAND_BINARY,[area,...args,'--state',app.State],{encoding:'utf8',windowsHide:true,timeout:15000}));
    browser=await chromium.launch({headless:true});
    const context=await browser.newContext({viewport:{width:320,height:900},isMobile:true,colorScheme:'dark'});
    const a=await context.newPage(), b=await context.newPage();
    const requests=[],errors=[];
    for(const [page,app] of [[a,session.a],[b,session.b]]){
      page.on('pageerror',error=>errors.push(String(error)));
      page.on('request',request=>requests.push([request,app.URL]));
      await page.goto(`${app.URL}/?lang=en#operator=${app.Token}`);
      assert.equal(requests.some(([r])=>r.url().endsWith('/_beacon/contacts.js')),page===b);
      await page.locator('nav a[href="#people"]').click();
      await page.locator('#contact-invite-create').waitFor();
      await page.waitForFunction(()=>document.querySelector('#contacts-state').textContent.includes('No saved contacts'));
      await page.locator('#contact-invite-create').click();
      await page.locator('#contact-invite-qr').waitFor();
    }
    async function decode(page,name){
      const png=await page.locator('#contact-invite-qr').getAttribute('src');
      assert.ok(png.startsWith('data:image/png;base64,'));
      const file=path.join(directory,name+'.png');
      await fs.writeFile(file,Buffer.from(png.split(',')[1],'base64'));
      if(process.env.BEACON_SCREENSHOTS)await fs.copyFile(file,path.join(process.env.BEACON_SCREENSHOTS,`invite-${name}.png`));
      const decoded=execFileSync('python',['-c','import sys; sys.path.insert(0,sys.argv[1]); import zxingcpp; from PIL import Image; values=zxingcpp.read_barcodes(Image.open(sys.argv[2])); assert len(values)==1, "QR decode failed"; sys.stdout.write(values[0].text)',process.env.BEACON_QR_READER_PATH,file],{encoding:'utf8',windowsHide:true,timeout:15000});
      assert.equal(decoded,await page.locator('#contact-invite-text').inputValue());
      return decoded;
    }
    const inviteA=await decode(a,'a'),inviteB=await decode(b,'b');
    for(const [page,text,name] of [[a,inviteB,'Private friend <literal>'],[b,inviteA,'Other computer']]){
      await page.locator('#contact-accept-text').fill(text);
      await page.locator('#contact-name').fill(name);
      await page.locator('#contact-accept-form button[type=submit]').click();
      await page.locator('#contacts-list article').waitFor();
      assert.match(await page.locator('#contacts-list .contact-trust').innerText(),/not compared/);
    }
    assert.equal(cli(session.a,'people','list').contacts[0].verified,false);
    assert.equal(cli(session.b,'people','list').contacts[0].verified,false);
    const numberA=await a.locator('#contacts-list .contact-number').textContent();
    const numberB=await b.locator('#contacts-list .contact-number').textContent();
    assert.equal(numberA,numberB);
    await a.locator('#contacts-list summary').click();
    const comparison=a.locator('#contacts-list input[name=safety_number]');
    await comparison.fill('123456');await comparison.focus();
    await a.locator('#contact-accept-text').fill('retained invite draft');
    await a.locator('#contact-name').fill('Draft name');
    await comparison.focus();await delay(2300);
    assert.equal(await comparison.inputValue(),'123456');assert.equal(await comparison.evaluate(node=>node===document.activeElement),true);
    await a.locator('#language-toggle').click();
    await a.waitForFunction(()=>document.querySelector('#contacts-title').textContent==='Save kora contacts');
    assert.equal(await comparison.inputValue(),'123456');assert.equal(await a.locator('#contact-accept-text').inputValue(),'retained invite draft');
    await a.locator('#language-toggle').click();
    await a.waitForFunction(()=>document.querySelector('#contacts-title').textContent==='Saved contacts');
    await comparison.fill('0'.repeat(78));
    await a.locator('#contacts-list button[type=submit]').click();
    await a.waitForFunction(()=>document.querySelector('#contacts-state').textContent.includes('does not match'));
    assert.equal(cli(session.a,'people','list').contacts[0].verified,false);
    await comparison.fill(numberB);await a.locator('#contacts-list button[type=submit]').click();
    await a.waitForFunction(()=>document.querySelector('#contacts-list .contact-trust').textContent.includes('Verified in person'));
    assert.equal(cli(session.a,'people','list').contacts[0].verified,true);
    assert.equal(cli(session.b,'people','list').contacts[0].verified,false,'verification must remain a local human decision');
    await b.locator('#contacts-list summary').click();
    await b.locator('#contacts-list input[name=safety_number]').fill(numberA);
    await b.locator('#contacts-list button[type=submit]').click();
    await b.waitForFunction(()=>document.querySelector('#contacts-list .contact-trust').textContent.includes('Verified in person'));
    for(const scheme of ['dark','light']){
      await a.emulateMedia({colorScheme:scheme});
      for(const language of ['en','bn']){
        if(await a.locator('html').getAttribute('lang')!==(language==='en'?'en':'bn-Latn'))await a.locator('#language-toggle').click();
        await a.waitForFunction(lang=>document.querySelector('#contacts-title').textContent===(lang==='en'?'Saved contacts':'Save kora contacts'),language);
        assert.match(await a.locator('#contact-session-permission').innerText(),language==='en'?/^Accepting/:/^Invite accept/);
        assert.equal(await a.locator('#contact-accept-form button[type=submit]').getAttribute('aria-describedby'),'contact-session-permission');
        assert.equal(await a.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
        assert.equal(await a.locator('#contacts-list h3').textContent(),'Private friend <literal>');
        assert.equal(await a.locator('#contacts-list h3 literal').count(),0);
        await a.evaluate(await fs.readFile(process.env.BEACON_AXE,'utf8'));
        const violations=await a.evaluate(async()=>(await axe.run(document,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations);
        assert.deepEqual(violations.map(v=>v.id),[],`${language}/${scheme} accessibility`);
        await a.evaluate(()=>document.activeElement?.blur());
        if(process.env.BEACON_SCREENSHOTS)await a.screenshot({path:path.join(process.env.BEACON_SCREENSHOTS,`contacts-${language}-${scheme}.png`),fullPage:true});
      }
    }
    const guest=await browser.newContext();const page=await guest.newPage();
    await page.goto(session.a.URL+'/#people');
    await page.waitForFunction(()=>document.querySelector('#contacts-state')?.textContent.includes('launcher'));
    assert.equal(await page.locator('#contact-invite-create').isDisabled(),true);
    assert.equal(await page.locator('#contacts-list article').count(),0);
    for(const endpoint of ['contacts','contacts/invite']){
      const response=await page.request.get(session.a.URL+'/_beacon/api/'+endpoint);
      assert.equal(response.status(),403);
    }
    const publicPeople=await page.request.get(session.a.URL+'/_beacon/api/people');
    assert.equal((await publicPeople.text()).includes('Private friend'),false);
    await guest.close();
    cli(session.a,'network','paths','--mode','internet');
    const limit=Date.now()+10000;
    for(;;){const paths=cli(session.a,'network','paths');if(paths.policy.mode==='internet'&&!paths.lan.running)break;assert.ok(Date.now()<limit);await delay(50);}
    await a.waitForFunction(()=>document.querySelector('#contacts-list .contact-trust').textContent.includes('verify kora'));
    for(;;){
      try{if(cli(session.a,'people','list').contacts[0].verified)break;}
      catch(error){if(!String(error.stderr).includes('503'))throw error;}
      assert.ok(Date.now()<limit,'offline contact owner did not restart');await delay(50);
    }
    const saved=cli(session.a,'people','list').contacts[0];
    await a.locator('#contacts-list [data-action=message-saved-contact]').click();
    await a.waitForFunction(peer=>document.querySelector('#message-peer').value===peer,saved.public_key);
    assert.ok((await a.locator('#message-body').getAttribute('aria-describedby')).split(' ').includes('message-connection'));
    for(const scheme of ['dark','light']){
      await a.emulateMedia({colorScheme:scheme});
      for(const language of ['en','bn']){
        if(await a.locator('html').getAttribute('lang')!==(language==='en'?'en':'bn-Latn'))await a.locator('#language-toggle').click();
        await a.waitForFunction(lang=>document.querySelector('#message-connection').textContent.startsWith(lang==='en'?'Sending':'Message pathale'),language);
        assert.equal(await a.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
        await a.evaluate(await fs.readFile(process.env.BEACON_AXE,'utf8'));
        assert.deepEqual((await a.evaluate(async()=>(await axe.run(document,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations)).map(v=>v.id),[],`${language}/${scheme} composer permission accessibility`);
        await a.evaluate(()=>document.activeElement?.blur());
        if(process.env.BEACON_SCREENSHOTS)await a.screenshot({path:path.join(process.env.BEACON_SCREENSHOTS,`contacts-composer-${language}-${scheme}.png`),fullPage:true});
      }
    }
    await a.locator('#message-body').fill('Message to a saved contact while transport is off');
    const beforeSend=requests.length;
    const acceptance=a.waitForResponse(response=>response.request().method()==='POST'&&new URL(response.url()).pathname==='/_beacon/api/messages');
    await a.locator('#message-send').click();
    const accepted=await acceptance;assert.equal(accepted.status(),202,await accepted.text());
    assert.ok(requests.slice(beforeSend).some(([request])=>new URL(request.url()).pathname==='/_beacon/api/status'),'message mutation must fetch current CSRF after UI reload');
    await a.waitForFunction(()=>document.querySelector('#message-list').textContent.includes('Message to a saved contact while transport is off'));
    const messages=cli(session.a,'messages','list','--peer',saved.public_key).messages;
    assert.equal(messages.length,1);assert.equal(messages[0].status,'queued');assert.equal(messages[0].path,'');
    for(const [request,origin] of requests){
      const url=new URL(request.url());if(url.protocol==='data:')continue;
      assert.equal(url.origin,origin,'contact flow made an outside request');
      if(!url.pathname.startsWith('/_beacon/api/'))assert.equal(request.headers()['x-beacon-operator'],undefined);
    }
    assert.deepEqual(errors,[]);
    await fs.writeFile(path.join(directory,'stop'),'stop');assert.equal(await done,0,output);
    console.log('PASS actual two-node QR PNG decode/accept, explicit independent safety comparison, private API/CLI persistence, offline store, drafts/focus, both languages/themes, 320px, axe AA');
  } finally {
    if(browser)await browser.close();
    await fs.writeFile(path.join(directory,'stop'),'stop');
    const code=await done;
    assert.equal(path.dirname(directory),path.resolve(os.tmpdir()));assert.ok(path.basename(directory).startsWith('beacon-contacts-browser-'));
    await fs.rm(directory,{recursive:true,force:true});assert.equal(code,0,output);
  }
})().catch(error=>{console.error(error);process.exitCode=1;});
