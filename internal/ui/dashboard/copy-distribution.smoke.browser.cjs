const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-copy-distribution-smoke-'));
  let output='',exited=false,browser,failure;
  const child=spawn(process.env.BEACON_COPY_DISTRIBUTION_BROWSER_BINARY,['-test.run=^TestSavedCopyDistributionBrowserFixture$','-test.v'],{env:{...process.env,BEACON_COPY_DISTRIBUTION_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',part=>output+=part);child.stderr.on('data',part=>output+=part);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let session;const deadline=Date.now()+25000;
    while(!session){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'fixture did not start');try{session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT'&&!(error instanceof SyntaxError))throw error;await delay(20)}}
    browser=await chromium.launch({headless:true});const context=await browser.newContext({viewport:{width:390,height:844},colorScheme:'dark'}),errors=[],external=[];
    await context.route('**/*',route=>{const url=new URL(route.request().url());if(url.hostname!=='127.0.0.1'){external.push(url.href);return route.abort()}return route.continue()});
    const keeper=await context.newPage(),receiver=await context.newPage();for(const page of [keeper,receiver])page.on('pageerror',error=>errors.push(error.message));
    for(const[page,app]of [[keeper,session.keeper],[receiver,session.receiver]]){await page.goto(app.URL+'/?lang=en#operator='+app.Token);await page.locator('nav a[href="#sites"]').click();await page.locator('#remote-site-peer').waitFor();await page.locator('#empty-state').waitFor()}
    await receiver.locator('#remote-site-peer option[value="'+session.keeper_key+'"]').waitFor({state:'attached'});await receiver.locator('#remote-site-peer').selectOption(session.keeper_key);await receiver.locator('#remote-site-browse').click();await receiver.getByText('This contact has not offered any sites on this page.',{exact:true}).waitFor();assert.equal(await receiver.locator('[data-copy-offer]').count(),0);
    let confirmations=0;keeper.on('dialog',async dialog=>{confirmations++;assert.ok(dialog.message().includes('saved copy'));await(confirmations===1?dialog.dismiss():dialog.accept())});
    const share=keeper.locator('#remote-sites-known [data-action="share-copy"]');await share.waitFor();await share.click();assert.equal(await share.textContent(),'Share saved copy with contacts');await share.click();await keeper.getByRole('button',{name:'Stop sharing saved copy',exact:true}).waitFor();assert.equal(confirmations,2);
    await receiver.locator('#remote-site-browse').click();const offer=receiver.locator('[data-copy-offer="'+session.copy.id+'"]');await offer.waitFor();assert.ok((await offer.textContent()).includes(session.source_key.slice(0,12)));await offer.getByRole('button',{name:'Keep a copy',exact:true}).click();
    const saved=receiver.locator('#remote-sites-known .home-site').filter({has:receiver.locator('[data-action="share-copy"]')});await saved.waitFor({timeout:20000});assert.ok((await saved.textContent()).includes('as of'));assert.equal(await receiver.locator('#remote-copy-state').textContent(),'Saved copy ready.');
    const screenshot=path.join(directory,'saved-copy-sharing-dark-390.png');await keeper.evaluate(()=>{document.activeElement?.blur();scrollTo(0,0)});await keeper.screenshot({path:screenshot,fullPage:true});assert.equal(await keeper.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);const titleBox=await keeper.locator('#remote-sites-known h3').boundingBox();assert.ok(titleBox.width>=200&&titleBox.height<100,'saved title must remain readable on mobile');
    await saved.getByRole('button',{name:'Open saved copy',exact:true}).click();await receiver.locator('#peer-site-open').waitFor();assert.ok((await receiver.locator('main').textContent()).includes('Saved copy'));assert.ok((await receiver.locator('main').textContent()).includes('as of:'));assert.ok((await receiver.locator('main').textContent()).includes(session.source_key));
    await receiver.locator('#peer-site-open').click();await receiver.getByRole('heading',{name:'Saved distribution demo',exact:true}).waitFor();assert.equal(await receiver.evaluate(()=>window.savedDistributionLoaded),true);
    await keeper.getByRole('button',{name:'Stop sharing saved copy',exact:true}).click();await keeper.getByRole('button',{name:'Share saved copy with contacts',exact:true}).waitFor();await receiver.reload();await receiver.getByText('Original publisher is offline.',{exact:true}).waitFor();
    assert.deepEqual(errors,[]);assert.deepEqual(external,[]);console.log(JSON.stringify({result:'passed',screenshot,checks:['local Keep does not publish','cancel then explicit copy consent','contact offer from keeper with host offline','original signer preserved','verified download','saved/as-of launcher','sandboxed original page','stop does not recall received copy','390px layout']}));
  }catch(error){failure=error;throw error}finally{if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');let timer;try{const code=await Promise.race([done,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error('fixture did not join')),15000))]);if(code!==0&&!failure)throw new Error(output)}finally{clearTimeout(timer)}}
})().catch(error=>{console.error(error);process.exitCode=1});
