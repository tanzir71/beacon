// Real two-app encrypted delivery and private message-path evidence.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const os=require('node:os');
const {spawn,execFileSync}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT||'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
 const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-delivery-browser-'));
 let browser,output='',exited=false;
 const child=spawn(process.env.BEACON_DELIVERY_TEST_BINARY,['-test.run=^TestContactsBrowserApplicationFixture$','-test.v'],{env:{...process.env,BEACON_CONTACTS_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
 child.stdout.on('data',data=>{output+=data});child.stderr.on('data',data=>{output+=data});
 const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
 try{
  let session;const deadline=Date.now()+25000;
  while(!session){assert.equal(exited,false,output);assert.ok(Date.now()<deadline);try{session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT')throw error;await delay(20)}}
  const cli=(app,...args)=>JSON.parse(execFileSync(process.env.BEACON_DELIVERY_COMMAND_BINARY,['--lang','en',...args,'--state',app.State],{encoding:'utf8',windowsHide:true,timeout:15000}));
  const a=cli(session.a,'people','identity'),b=cli(session.b,'people','identity');
  const invitation=cli(session.b,'people','invite');cli(session.a,'people','accept','--invite',invitation.text,'--name','Delivery fixture');
  const readyUntil=Date.now()+10000;
  while(!cli(session.a,'people','list').people.some(person=>person.id===b.public_key&&person.reachable)){assert.ok(Date.now()<readyUntil,'signed introduction did not authenticate');await delay(40)}
  const sent=cli(session.a,'messages','send','--to',b.public_key,'--body','Actual encrypted delivery with path evidence');
  let saved;
  while(!saved){const value=cli(session.a,'messages','list','--peer',b.public_key).messages.find(message=>message.id===sent.id);if(value?.status==='delivered'){saved=value;break}assert.ok(Date.now()<readyUntil,'device acknowledgement did not arrive');await delay(40)}
  assert.equal(saved.first_path,'beacon');assert.equal(saved.paths.length,1);assert.equal(saved.paths[0].outcomes.delivered,1);
  assert.equal(cli(session.b,'messages','list','--peer',a.public_key).messages.length,1);
  browser=await chromium.launch({headless:true});const context=await browser.newContext({viewport:{width:320,height:900},isMobile:true,colorScheme:'dark'});
  await context.addInitScript({path:process.env.BEACON_AXE});const page=await context.newPage();page.setDefaultTimeout(10000);
  const requests=[],errors=[];page.on('request',request=>requests.push(request));page.on('pageerror',error=>errors.push(String(error)));
  await page.goto(`${session.a.URL}/?lang=en#operator=${session.a.Token}`);await page.locator('nav a[href="#home"][aria-current]').waitFor();
  assert.equal(requests.some(request=>new URL(request.url()).pathname.includes('/i18n/delivery/')),false,'Home loaded message-path strings');
  await page.locator('nav a[href="#messages"]').click();await page.locator('#message-peer').fill(b.public_key);await page.locator('#conversation-form').evaluate(form=>form.requestSubmit());
  const row=page.locator('#message-list article').filter({hasText:sent.body});
  await row.locator('.message-path-details summary').waitFor();await row.locator('.message-path-details summary').click();
  assert.ok((await row.innerText()).includes('Confirmed first'));assert.ok((await row.innerText()).includes('Beacon network'));
  await row.locator('.message-path-details summary').focus();await page.locator('#message-body').fill('retained message draft');await row.locator('.message-path-details summary').focus();await delay(2300);
  assert.equal(await row.locator('.message-path-details summary').evaluate(node=>node===document.activeElement),true,'poll replaced focused evidence');
  cli(session.a,'messages','send','--to',b.public_key,'--body','A second message preserves the open first evidence');
  await page.waitForFunction(()=>document.querySelectorAll('#message-list article').length===2);
  assert.equal(await row.locator('details').evaluate(node=>node.open),true,'new message closed old evidence');
  assert.equal(await page.locator('#message-body').inputValue(),'retained message draft');
  for(const theme of ['dark','light']){await page.emulateMedia({colorScheme:theme});for(const language of ['en','bn']){
   if(await page.locator('html').getAttribute('lang')!==(language==='en'?'en':'bn-Latn'))await page.locator('#language-toggle').click();
   await page.waitForFunction(language=>document.querySelector('.message-path-details summary')?.textContent===(language==='en'?'Delivery paths':'Pouchhanor poth'),language);
   assert.equal(await row.locator('details').evaluate(node=>node.open),true);assert.equal(await page.locator('#message-body').inputValue(),'retained message draft');
   assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
   const violations=await page.evaluate(async()=>(await axe.run(document,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa','wcag22aa']}})).violations);assert.deepEqual(violations,[]);
   if(process.env.BEACON_SCREENSHOTS){await page.locator('#message-body').focus();await page.evaluate(()=>{document.querySelector('#message-list').scrollTop=0;window.scrollTo(0,0)});await page.screenshot({path:path.join(process.env.BEACON_SCREENSHOTS,`delivery-${language}-${theme}.png`),fullPage:true})}
  }}
  const guest=await browser.newContext();assert.equal((await guest.request.get(`${session.a.URL}/_beacon/api/messages?peer=${b.public_key}`)).status(),403);await guest.close();
  for(const request of requests){const url=new URL(request.url());assert.equal(url.origin,new URL(session.a.URL).origin);if(!url.pathname.startsWith('/_beacon/api/'))assert.equal(request.headers()['x-beacon-operator'],undefined)}
  assert.deepEqual(errors,[]);console.log('PASS real SDK/LAN device acknowledgement and private per-path API/CLI/UI evidence, one recipient event, focus/disclosures/drafts, lazy catalog, both languages/themes, 320px and axe AA');
 }finally{
  if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');assert.equal(await done,0,output);
  assert.equal(path.dirname(directory),path.resolve(os.tmpdir()));assert.ok(path.basename(directory).startsWith('beacon-delivery-browser-'));await fs.rm(directory,{recursive:true,force:true});
 }
})().catch(error=>{console.error(error);process.exitCode=1});
