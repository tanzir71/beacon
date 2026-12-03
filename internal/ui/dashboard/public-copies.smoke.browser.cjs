const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-public-copies-smoke-'));
  let output='',exited=false,browser,failure;
  const child=spawn(process.env.BEACON_PUBLIC_COPIES_BROWSER_BINARY,['-test.run=^TestPublicSavedCopiesBrowserFixture$','-test.v'],{env:{...process.env,BEACON_PUBLIC_COPIES_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',part=>output+=part);child.stderr.on('data',part=>output+=part);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let session;const deadline=Date.now()+25000;
    while(!session){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'fixture did not start');try{session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT'&&!(error instanceof SyntaxError))throw error;await delay(20)}}
    browser=await chromium.launch({headless:true});const context=await browser.newContext({viewport:{width:390,height:844},colorScheme:'dark'}),errors=[],external=[];
    await context.route('**/*',route=>{const url=new URL(route.request().url());if(url.hostname!=='127.0.0.1'){external.push(url.href);return route.abort()}return route.continue()});
    const keeper=await context.newPage(),viewer=await context.newPage();for(const page of [keeper,viewer])page.on('pageerror',error=>errors.push(error.message));
    for(const[page,app]of [[keeper,session.keeper],[viewer,session.viewer]]){await page.goto(app.URL+'/?lang=en#operator='+app.Token);await page.locator('nav a[href="#messages"]').click();await page.getByRole('button',{name:'Public Squares',exact:true}).click();await page.locator('#square-current-title').filter({hasText:session.scope}).waitFor()}
    const site=keeper.locator('.square-post[data-post-id="'+session.listing.id+'"]');await site.locator('[data-action="square-keep-site"]').click();await keeper.locator('#remote-copy-state').filter({hasText:'Saved copy ready.'}).waitFor({timeout:20000});
    await fs.writeFile(path.join(directory,'stop-source'),'stop');while(true){try{await fs.stat(path.join(directory,'source-stopped'));break}catch(error){if(error.code!=='ENOENT')throw error;await delay(20)}}
    await keeper.locator('#remote-sites-known [data-action="square-copy-share"]').click();await keeper.locator('#site-square-dialog').waitFor();await keeper.locator('#site-square-scope').selectOption(session.scope);
    let confirmations=0;keeper.on('dialog',async dialog=>{confirmations++;assert.ok(dialog.message().includes('saved copy'));await(confirmations===1?dialog.dismiss():dialog.accept())});
    const publish=keeper.locator('#site-square-dialog button[type="submit"]');await publish.click();assert.equal(await keeper.locator('#site-square-dialog [data-action="square-stop"]').count(),0);await publish.click();await keeper.getByText('Public copy listing posted. People in the selected scope may now download this copy.',{exact:true}).waitFor();assert.equal(confirmations,2);
    const offered=viewer.locator('#square-posts .square-post').filter({hasText:'Offered saved copy:'}).filter({hasText:session.listing.author});await offered.waitFor({timeout:20000});assert.ok((await offered.textContent()).includes(session.listing.author),JSON.stringify({expected:session.listing.author,actual:await offered.textContent()}));assert.equal((await offered.textContent()).includes('beacon-square-copy:'),false);
    await offered.getByRole('button',{name:'Keep a copy',exact:true}).click();await viewer.locator('#remote-copy-state').filter({hasText:'Saved copy ready.'}).waitFor({timeout:20000});assert.ok((await viewer.locator('#remote-sites-known').textContent()).includes('Saved copy, as of:'));
    const screenshot=path.join(directory,'public-saved-copy-sharing-dark-390.png');await keeper.evaluate(()=>{document.activeElement?.blur();scrollTo(0,0)});await keeper.screenshot({path:screenshot,fullPage:true});assert.equal(await keeper.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    await viewer.locator('#remote-sites-known').getByRole('button',{name:'Open saved copy',exact:true}).click();await viewer.locator('#peer-site-open').waitFor();assert.ok((await viewer.locator('main').textContent()).includes('Saved copy'));assert.ok((await viewer.locator('main').textContent()).includes(session.listing.author));await viewer.locator('#peer-site-open').click();await viewer.getByRole('heading',{name:'Public saved copy',exact:true}).waitFor();assert.equal(await viewer.evaluate(()=>window.publicSavedCopyLoaded),true);
    await keeper.locator('#site-square-dialog [data-action="square-stop"]').click();await keeper.getByText('Public access stopped. Earlier public posts and copies may remain with others.',{exact:true}).waitFor();await viewer.reload();await viewer.getByText('The original host can be offline.',{exact:true}).waitFor();
    assert.deepEqual(errors,[]);assert.deepEqual(external,[]);console.log(JSON.stringify({result:'passed',screenshot,checks:['Keep public site without contacts','original host offline','copy-specific public consent','signed public copy listing','Keep from keeper','original signer/as-of','saved launcher and sandbox','received copy survives stop','390px layout']}));
  }catch(error){failure=error;throw error}finally{if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');let timer;try{const code=await Promise.race([done,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error('fixture did not join')),15000))]);if(code!==0&&!failure)throw new Error(output)}finally{clearTimeout(timer)}}
})().catch(error=>{console.error(error);process.exitCode=1});
