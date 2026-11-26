// Real API/CLI/UI SMS introduction exchange while both transports are stopped.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn,execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve,ms));
const gsm = '@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞ\x1bÆæßÉ !"#¤%&\'()*+,-./0123456789:;<=>?¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà';
(async () => {
  assert.ok(process.env.BEACON_CONTACTS_BROWSER_TEST_BINARY);
  assert.ok(process.env.BEACON_CONTACTS_COMMAND_BINARY);
  assert.ok(process.env.BEACON_AXE);
  const directory = await fs.mkdtemp(path.join(os.tmpdir(),'beacon-sms-browser-'));
  let browser, output='', exited=false;
  const child=spawn(process.env.BEACON_CONTACTS_BROWSER_TEST_BINARY,['-test.run=^TestContactsBrowserApplicationFixture$','-test.v'],{env:{...process.env,BEACON_CONTACTS_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',chunk=>{output+=chunk;});child.stderr.on('data',chunk=>{output+=chunk;});
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code);});});
  try {
    let session;
    const deadline=Date.now()+25000;
    while(!session){
      assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'fixture did not start');
      try{session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'));}
      catch(error){if(error.code!=='ENOENT')throw error;await delay(20);}
    }
    const cli=(app,area,...args)=>JSON.parse(execFileSync(process.env.BEACON_CONTACTS_COMMAND_BINARY,[area,...args,'--state',app.State],{encoding:'utf8',windowsHide:true,timeout:15000}));
    browser=await chromium.launch({headless:true});
    const context=await browser.newContext({viewport:{width:320,height:900},isMobile:true,colorScheme:'dark'});
    const page=await context.newPage(),requests=[],errors=[];
    page.on('pageerror',error=>errors.push(String(error)));page.on('request',request=>requests.push(request));
    await page.goto(`${session.a.URL}/?lang=en#operator=${session.a.Token}`);
    assert.equal(requests.some(r=>r.url().endsWith('/_beacon/contacts.js')),false);
    await page.locator('nav a[href="#people"]').click();
    await page.waitForFunction(()=>document.querySelector('#contacts-state')?.textContent.includes('No saved contacts'));
    // Switching formats must show only the current representation.
    await page.locator('#contact-sms-create').click();
    await page.waitForFunction(()=>document.querySelector('#contact-invite-text').value.startsWith('BS1:'));
    assert.equal(await page.locator('#contact-invite-qr').isHidden(),true);
    assert.equal(await page.locator('#contact-invite-qr').getAttribute('src'),null);
    await page.locator('#contact-invite-create').click();
    await page.waitForFunction(()=>document.querySelector('#contact-invite-text').value.startsWith('beacon:invite:v1:'));
    assert.equal(await page.locator('#contact-invite-qr').isVisible(),true);
    assert.equal(await page.locator('#contact-sms-length').isHidden(),true);
    await page.locator('#contact-sms-create').click();
    await page.waitForFunction(()=>document.querySelector('#contact-invite-text').value.startsWith('BS1:'));
    const inviteA=await page.locator('#contact-invite-text').inputValue();
    const generatedB=cli(session.b,'people','invite','--format','sms'),inviteB=generatedB.text;
    assert.equal(generatedB.format,'sms');assert.equal(generatedB.qr_png,undefined);
    assert.equal(generatedB.characters,[...inviteB].length);
    for(const code of [inviteA,inviteB]){
      assert.ok(code.startsWith('BS1:'));assert.ok([...code].length<=160);
      for(const c of code)assert.ok(c!=='\x1b'&&gsm.includes(c),'not one GSM7 septet');
    }
    assert.ok((await page.locator('#contact-sms-length').innerText()).includes(`${inviteA.length}/160`));
    assert.equal(await page.locator('#contact-invite-qr').isHidden(),true);
    for(const app of [session.a,session.b]){
      cli(app,'network','paths','--mode','internet');
      const limit=Date.now()+10000;
      for(;;){
        const paths=cli(app,'network','paths');
        if(paths.policy.mode==='internet'&&!paths.lan.running)break;
        assert.ok(Date.now()<limit,'transport did not stop');await delay(50);
      }
      for(;;){
        try{cli(app,'people','list');break;}
        catch(error){if(!String(error.stderr).includes('503'))throw error;}
        assert.ok(Date.now()<limit,'offline contact owner not ready');await delay(50);
      }
    }
    const broken=[...inviteB];broken[5]=broken[5]==='A'?'B':'A';
    await page.locator('#contact-accept-text').fill(broken.join(''));
    await page.locator('#contact-accept-form button[type=submit]').click();
    await page.waitForFunction(()=>document.querySelector('#contacts-state').textContent.includes('complete Beacon invite'));
    assert.equal(cli(session.a,'people','list').contacts.length,0,'corruption created a contact');
    await page.locator('#contact-accept-text').fill(inviteB);
    await page.locator('#contact-name').fill('SMS friend <literal>');
    await page.locator('#contact-accept-form button[type=submit]').click();
    await page.locator('#contacts-list article').waitFor();
    cli(session.b,'people','accept','--invite',inviteA,'--name','Other computer');
    const contactA=cli(session.a,'people','list').contacts[0],contactB=cli(session.b,'people','list').contacts[0];
    assert.equal(contactA.verified,false);assert.equal(contactB.verified,false);
    assert.equal(contactA.reachable,false);assert.equal(contactB.reachable,false);
    assert.notEqual(contactA.public_key,contactB.public_key);assert.equal(contactA.safety_number,contactB.safety_number);
    await page.locator('#contacts-list summary').click();
    await page.locator('#contacts-list input[name=safety_number]').fill(contactB.safety_number);
    await page.locator('#contacts-list button[type=submit]').click();
    await page.waitForFunction(()=>document.querySelector('#contacts-list .contact-trust').textContent.includes('Verified in person'));
    assert.equal(cli(session.a,'people','list').contacts[0].verified,true);
    assert.equal(cli(session.b,'people','list').contacts[0].verified,false,'comparison is an independent local choice');
    cli(session.b,'people','verify','--peer',contactB.public_key,'--safety-number',contactA.safety_number);
    assert.equal(cli(session.b,'people','list').contacts[0].verified,true);
    for(const scheme of ['dark','light']){
      await page.emulateMedia({colorScheme:scheme});
      for(const language of ['en','bn']){
        if(await page.locator('html').getAttribute('lang')!==(language==='en'?'en':'bn-Latn'))await page.locator('#language-toggle').click();
        await page.waitForFunction(lang=>document.querySelector('#contacts-title').textContent===(lang==='en'?'Saved contacts':'Save kora contacts'),language);
        assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
        assert.equal(await page.locator('#contacts-list h3').textContent(),'SMS friend <literal>');
        assert.equal(await page.locator('#contacts-list h3 literal').count(),0);
        assert.equal(await page.locator('#contact-invite-text').inputValue(),inviteA);
        await page.evaluate(await fs.readFile(process.env.BEACON_AXE,'utf8'));
        const violations=await page.evaluate(async()=>(await axe.run(document,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations);
        assert.deepEqual(violations.map(v=>v.id),[],`${language}/${scheme} accessibility`);
        if(process.env.BEACON_SCREENSHOTS)await page.screenshot({path:path.join(process.env.BEACON_SCREENSHOTS,`sms-${language}-${scheme}.png`),fullPage:true});
      }
    }
    const guest=await browser.newContext(),publicPage=await guest.newPage();
    await publicPage.goto(session.a.URL+'/#people');
    await publicPage.waitForFunction(()=>document.querySelector('#contacts-state')?.textContent.includes('launcher'));
    assert.equal(await publicPage.locator('#contact-sms-create').isDisabled(),true);
    assert.equal(await publicPage.locator('#contacts-list article').count(),0);
    assert.equal((await publicPage.request.get(session.a.URL+'/_beacon/api/contacts/invite?format=sms')).status(),403);
    assert.equal((await publicPage.request.get(session.a.URL+'/_beacon/api/people')).status(),200);
    await guest.close();
    for(const request of requests){
      const url=new URL(request.url());if(url.protocol==='data:')continue;
      assert.equal(url.origin,session.a.URL,'SMS flow made an outside request');
      if(!url.pathname.startsWith('/_beacon/api/'))assert.equal(request.headers()['x-beacon-operator'],undefined);
    }
    assert.deepEqual(errors,[]);
    await fs.writeFile(path.join(directory,'stop'),'stop');assert.equal(await done,0,output);
    console.log('PASS real two-node SMS API/CLI/UI, QR switching, GSM7 bounds, corruption refusal, transport-off acceptance, independent safety comparison, private API, 320px, both languages/themes and axe AA');
  } finally {
    if(browser)await browser.close();
    await fs.writeFile(path.join(directory,'stop'),'stop');const code=await done;
    assert.equal(path.dirname(directory),path.resolve(os.tmpdir()));assert.ok(path.basename(directory).startsWith('beacon-sms-browser-'));
    await fs.rm(directory,{recursive:true,force:true});assert.equal(code,0,output);
  }
})().catch(error=>{console.error(error);process.exitCode=1;});
