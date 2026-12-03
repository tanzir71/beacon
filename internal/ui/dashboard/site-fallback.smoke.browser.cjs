const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-site-fallback-smoke-'));
  let output='',exited=false,browser,failure;
  const child=spawn(process.env.BEACON_SITE_FALLBACK_BROWSER_BINARY,['-test.run=^TestSiteFallbackBrowserFixture$','-test.v'],{env:{...process.env,BEACON_SITE_FALLBACK_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',part=>output+=part);child.stderr.on('data',part=>output+=part);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let session;const deadline=Date.now()+25000;
    while(!session){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'fixture did not start');try{session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT'&&!(error instanceof SyntaxError))throw error;await delay(20)}}
    browser=await chromium.launch({headless:true});const context=await browser.newContext({viewport:{width:390,height:844},colorScheme:'dark'}),errors=[],external=[];
    await context.route('**/*',route=>{const url=new URL(route.request().url());if(url.hostname!=='127.0.0.1'){external.push(url.href);return route.abort()}return route.continue()});
    const page=await context.newPage();page.on('pageerror',error=>errors.push(error.message));await page.goto(session.viewer.URL+'/?lang=en#operator='+session.viewer.Token);await page.locator('nav a[href="#messages"]').click();await page.getByRole('button',{name:'Public Squares',exact:true}).click();
    const row=page.locator('.square-post[data-post-id="'+session.listing.id+'"]');await row.locator('[data-action="square-open-site"]').click();
    await page.locator('#peer-site-open').waitFor({timeout:30000});const text=await page.locator('main').textContent();assert.ok(text.includes('Saved copy'));assert.ok(text.includes('as of:'));assert.ok(text.includes(session.listing.author));assert.equal(text.includes('Live site'),false);
    const screenshot=path.join(directory,'automatic-saved-fallback-dark-390.png');await page.screenshot({path:screenshot,fullPage:true});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    await page.locator('#peer-site-open').click();await page.getByRole('heading',{name:'Public saved copy',exact:true}).waitFor();assert.equal(await page.evaluate(()=>window.publicSavedCopyLoaded),true);
    assert.deepEqual(errors,[]);assert.deepEqual(external,[]);console.log(JSON.stringify({result:'passed',screenshot,checks:['Open original listing with host offline','automatic current-scope keeper search','revoked nonce bypassed only by fresh grant','verified background download','automatic saved/as-of launcher','original publisher','sandboxed original page','390px layout']}));
  }catch(error){failure=error;throw error}finally{if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');let timer;try{const code=await Promise.race([done,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error('fixture did not join')),15000))]);if(code!==0&&!failure)throw new Error(output)}finally{clearTimeout(timer)}}
})().catch(error=>{console.error(error);process.exitCode=1});
