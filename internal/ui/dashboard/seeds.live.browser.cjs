// Real command-owned store, SDK signatures and operator capability; no API mocks.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn,execFileSync} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve=>setTimeout(resolve,ms));

(async()=>{
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-seeds-browser-'));
  let output='',browser,exited=false;
  const child=spawn(process.env.BEACON_SEEDS_BROWSER_TEST_BINARY,['-test.run=^TestContactsBrowserApplicationFixture$','-test.v'],{
    env:{...process.env,BEACON_CONTACTS_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe'],
  });
  child.stdout.on('data',data=>{output+=data});child.stderr.on('data',data=>{output+=data});
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let session;
    const deadline=Date.now()+25000;
    while(!session){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'fixture startup');try{session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT')throw error;await delay(20)}}
    const cli=(app,...args)=>JSON.parse(execFileSync(process.env.BEACON_SEEDS_COMMAND_BINARY,['--lang','en',...args,'--state',app.State],{encoding:'utf8',windowsHide:true,timeout:15000}));
    const explicitLists=app=>{
      const lists=cli(app,'network','seeds','list').lists,included=lists.filter(value=>value.included);
      assert.equal(included.length,1,'compiled default disappeared');assert.equal(included[0].enabled,false,'fixture default was re-enabled');
      return lists.filter(value=>!value.included);
    };
    cli(session.a,'network','paths','--mode','internet');
    const readyUntil=Date.now()+10000;
    for(;;){try{const facts=cli(session.a,'network','paths');if(facts.policy.mode==='internet'&&!facts.lan.running){cli(session.a,'network','seeds','list');break}}catch(error){if(!String(error.stderr).includes('503'))throw error}assert.ok(Date.now()<readyUntil,'offline seed owner readiness');await delay(30)}
    const target=cli(session.b,'people','identity');
    const now=Math.floor(Date.now()/1000);
    const internet=['wss://a.example/inbox','wss://b.example'];
    const manifest={version:2,id:'browser-list',name:'Private <lighthouses>',issued_at:now,expires_at:now+86400,entries:[{public_key:target.public_key,peer_id:target.peer_id,addresses:[`/ip4/127.0.0.1/tcp/1/p2p/${target.peer_id}`],network_bucket:'campus',roles:['rendezvous']}],internet_endpoints:internet};
    const manifestFile=path.join(directory,'manifest.json'),bundleFile=path.join(directory,'bundle.json');
    await fs.writeFile(manifestFile,JSON.stringify(manifest));
    const signed=cli(session.a,'network','seeds','sign',manifestFile);
    await fs.writeFile(bundleFile,JSON.stringify(signed));
    const bundle=cli(session.b,'network','seeds','cosign',bundleFile);
    const wire=JSON.stringify(bundle);
    await fs.writeFile(bundleFile,wire);
    const expected=cli(session.a,'network','seeds','review',bundleFile);
    assert.equal(expected.signers.length,2);
    assert.deepEqual(expected.internet_endpoints,internet);
    assert.equal(explicitLists(session.a).length,0);
    browser=await chromium.launch({headless:true});
    const context=await browser.newContext({viewport:{width:320,height:900},isMobile:true,colorScheme:'dark'});
    await context.addInitScript({path:process.env.BEACON_AXE});
    const page=await context.newPage();page.setDefaultTimeout(10000);
    const requests=[],errors=[];
    page.on('request',request=>requests.push(request));page.on('pageerror',error=>errors.push(String(error)));
    await page.goto(`${session.a.URL}/?lang=en#operator=${session.a.Token}`);
    await page.locator('nav a[href="#home"][aria-current]').waitFor();
    assert.equal(requests.some(request=>new URL(request.url()).pathname==='/_beacon/seeds.js'),false,'Home loaded seed controls');
    await page.locator('nav a[href="#network"]').click();
    await page.locator('#seed-input').waitFor();
    await page.locator('#seed-file').setInputFiles(bundleFile);
    await page.waitForFunction(wire=>document.querySelector('#seed-input').value===wire,wire);
    await page.locator('#seed-review-button').click();
    await page.locator('#seed-signers li').nth(1).waitFor();
    assert.equal(await page.locator('#seed-signers li').count(),2);
    assert.equal(await page.locator('#seed-review .seed-internet-address').count(),2);
    for(const endpoint of internet)assert.ok((await page.locator('#seed-review').innerText()).includes(endpoint));
    assert.equal(await page.locator('#seed-review a').count(),0,'review addresses became navigation links');
    for(const signer of expected.signers)assert.ok((await page.locator('#seed-review').innerText()).includes(signer.public_key));
    assert.ok((await page.locator('#seed-review').innerText()).includes('Private <lighthouses>'));
    assert.equal(await page.locator('#seed-review lighthouses').count(),0,'list name became HTML');
    assert.equal(await page.locator('#seed-import').isDisabled(),true);
    assert.match(await page.locator('.seed-consent').innerText(),/computers, message addresses and download sources/,'consent omitted source authority');
    await page.locator('#seed-confirm').check();
    assert.equal(await page.locator('#seed-import').isEnabled(),true);
    await page.locator('#seed-input').fill(wire+' ');
    assert.equal(await page.locator('#seed-import').isDisabled(),true,'editing retained stale approval');
    assert.equal(await page.locator('#seed-confirm').isChecked(),false);
    await page.locator('#seed-input').fill(wire.replace('"manifest":','"manifest":{},"manifest":'));
    await page.locator('#seed-review-button').click();
    await page.waitForFunction(()=>document.querySelector('#seeds-state').textContent.includes('invalid format'));
    assert.equal(await page.locator('#seed-import').isDisabled(),true,'browser normalized ambiguous signed JSON');
    const future=structuredClone(bundle);future.manifest.issued_at=Number.MAX_SAFE_INTEGER+1;future.manifest.expires_at=future.manifest.issued_at+1024;
    await page.locator('#seed-input').fill(JSON.stringify(future));await page.locator('#seed-review-button').click();
    await page.waitForFunction(()=>document.querySelector('#seed-review').textContent.includes('too far in the future'));
    assert.equal(await page.locator('#seed-signers li').count(),2,'unsupported dates hid signer evidence');
    assert.equal(await page.locator('#seed-import').isDisabled(),true);
    const bad=structuredClone(bundle);bad.signatures[1].signature='0'.repeat(128);
    await page.locator('#seed-input').fill(JSON.stringify(bad));
    await page.locator('#seed-review-button').click();
    await page.waitForFunction(()=>document.querySelector('#seed-signers').textContent.includes('Invalid signature'));
    assert.equal(await page.locator('#seed-import').isDisabled(),true);
    assert.equal(explicitLists(session.a).length,0,'bad review changed local approval');
    const endpointManifest={...manifest,id:'endpoints-only',entries:[]};
    const endpointFile=path.join(directory,'endpoint-manifest.json');await fs.writeFile(endpointFile,JSON.stringify(endpointManifest));
    const endpointOnly=cli(session.a,'network','seeds','sign',endpointFile);
    await page.locator('#seed-input').fill(JSON.stringify(endpointOnly));await page.locator('#seed-review-button').click();
    await page.waitForFunction(()=>document.querySelectorAll('#seed-signers li').length===1&&!document.querySelector('#seed-confirm').disabled);
    assert.equal(await page.locator('#seed-review .seed-internet-address').count(),2,'endpoint-only review was hidden');
    assert.equal(explicitLists(session.a).length,0,'endpoint review approved itself');
    await page.locator('#seed-input').fill(wire);
    await page.locator('#seed-review-button').click();
    await page.waitForFunction(()=>!document.querySelector('#seed-confirm').disabled);
    await page.locator('#seed-confirm').check();
    const beforeImport=requests.length;
    const imported=page.waitForResponse(response=>new URL(response.url()).pathname==='/_beacon/api/network/seeds/import'&&response.request().method()==='POST');
    await page.locator('#seed-import').click();assert.equal((await imported).status(),200);
    const cardSelector=`#seed-lists article[data-key="${expected.key}"]`,card=page.locator(cardSelector);
    await card.waitFor();
    const importRequests=requests.slice(beforeImport);
    assert.ok(importRequests.some(request=>new URL(request.url()).pathname==='/_beacon/api/status'),'import skipped fresh CSRF read');
    const payload=importRequests.find(request=>new URL(request.url()).pathname.endsWith('/seeds/import')).postDataJSON();
    assert.equal(payload.digest,expected.digest);assert.equal(payload.confirmed,true);assert.equal(typeof payload.bundle,'object');
    assert.equal(explicitLists(session.a)[0].enabled,true);
    const toggle=card.locator('[data-seed-action=toggle]');
    await toggle.click();
    await page.waitForFunction(selector=>document.querySelector(`${selector} .seed-enabled`).textContent.includes('Disabled'),cardSelector);
    assert.equal(explicitLists(session.a)[0].enabled,false);
    await toggle.focus();await page.locator('#seed-input').fill('retained draft');await toggle.focus();await delay(2300);
    assert.equal(await toggle.evaluate(node=>node===document.activeElement),true,'list refresh replaced focused control');
    assert.equal(await page.locator('#seed-input').inputValue(),'retained draft');
    const download=page.waitForEvent('download');await card.locator('[data-seed-action=export]').click();
    const exported=await download;const exportedFile=path.join(directory,'exported.json');await exported.saveAs(exportedFile);
    const publicBundle=JSON.parse(await fs.readFile(exportedFile,'utf8'));
    assert.deepEqual(publicBundle,bundle);assert.equal(publicBundle.enabled,undefined);assert.equal(publicBundle.approved_at,undefined);
    for(const theme of ['dark','light']){await page.emulateMedia({colorScheme:theme});for(const language of ['en','bn']){
      if(await page.locator('html').getAttribute('lang')!==(language==='en'?'en':'bn-Latn'))await page.locator('#language-toggle').click();
      await page.waitForFunction(language=>document.querySelector('#seeds-title').textContent===(language==='en'?'Connection lists':'Jogajoger talika'),language);
      await card.locator('details').evaluate(node=>node.open=true);
      assert.equal(await card.locator('.seed-internet-address').count(),2);
      assert.equal(await page.evaluate(()=>getComputedStyle(document.documentElement).colorScheme),theme);
      assert.equal(await page.locator('#seed-input').inputValue(),'retained draft');
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,`${language}/${theme} overflow`);
      const violations=await page.evaluate(async()=>(await axe.run(document,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa','wcag22aa']}})).violations);
      assert.deepEqual(violations,[],`${language}/${theme} axe`);
      if(process.env.BEACON_SCREENSHOTS){await page.locator('#seed-input').focus();await page.locator('#network-seeds').screenshot({path:path.join(process.env.BEACON_SCREENSHOTS,`seeds-${language}-${theme}.png`)})}
    }}
    const guestContext=await browser.newContext({viewport:{width:320,height:900}});const guest=await guestContext.newPage();
    await guest.goto(`${session.a.URL}/?lang=en`);await guest.locator('nav a[href="#network"]').click();
    await guest.waitForFunction(()=>document.querySelector('#seeds-state')?.textContent.includes('this computer'));
    assert.equal((await guest.locator('#network-seeds').innerText()).includes('Private <lighthouses>'),false);
    assert.equal((await guest.request.get(`${session.a.URL}/_beacon/api/network/seeds`)).status(),403);
    await guestContext.close();
    assert.equal(cli(session.a,'people','list').contacts.length,0);
    for(const request of requests){const url=new URL(request.url());if(url.protocol==='blob:')continue;assert.equal(url.origin,new URL(session.a.URL).origin,'outside request');if(!url.pathname.startsWith('/_beacon/api/'))assert.equal(request.headers()['x-beacon-operator'],undefined)}
    assert.deepEqual(errors,[]);
    console.log('PASS actual seed SDK co-signatures, review/import/disable/export, exact consent, stale/mixed-proof refusal, private API/CLI store, stopped transport, focus/drafts, both languages/themes, 320px and axe AA');
  }finally{
    if(browser)await browser.close();
    await fs.writeFile(path.join(directory,'stop'),'stop');
    assert.equal(await done,0,output);
    assert.equal(path.dirname(directory),path.resolve(os.tmpdir()));assert.ok(path.basename(directory).startsWith('beacon-seeds-browser-'));
    await fs.rm(directory,{recursive:true,force:true});
  }
})().catch(error=>{console.error(error);process.exitCode=1});
