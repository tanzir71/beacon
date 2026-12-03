const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-square-sites-smoke-'));
  let output='',exited=false,browser,failure;
  const child=spawn(process.env.BEACON_SQUARES_BROWSER_BINARY,['-test.run=^TestSquareSitesBrowserFixture$','-test.v'],{env:{...process.env,BEACON_SQUARE_SITE_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',part=>output+=part);child.stderr.on('data',part=>output+=part);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let session;const deadline=Date.now()+20000;
    while(!session){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'fixture did not start');try{session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT'&&!(error instanceof SyntaxError))throw error;await delay(20)}}
    browser=await chromium.launch({headless:true});const context=await browser.newContext({viewport:{width:390,height:844},colorScheme:'dark'}),errors=[],external=[];
    await context.route('**/*',route=>{const url=new URL(route.request().url());if(url.hostname!=='127.0.0.1'){external.push(url.href);return route.abort()}return route.continue()});
    const source=await context.newPage(),viewer=await context.newPage();for(const page of [source,viewer])page.on('pageerror',error=>errors.push(error.message));
    for(const[page,app]of [[source,session.source],[viewer,session.viewer]]){
      await page.goto(app.URL+'/?lang=en#operator='+app.Token);await page.locator('nav a[href="#messages"]').click();await page.getByRole('button',{name:'Public Squares',exact:true}).click();
      await page.locator('#square-scope').fill(session.scope);await page.locator('#square-consent').check();await page.locator('#square-join-form button').click();await page.locator('#square-current-title').filter({hasText:session.scope}).waitFor();
    }
    await source.locator('nav a[href="#sites"]').click();await source.locator('[data-action="square-share"]').waitFor({state:'attached'});
    const card=source.locator('.app-card').filter({has:source.locator('[data-action="square-share"]')}).first();await card.locator('.card-actions-toggle').click();await card.locator('[data-action="square-share"]').click();
    await source.locator('#site-square-dialog').waitFor();await source.locator('#site-square-scope option').filter({hasText:session.scope}).waitFor({state:'attached'});await source.locator('#site-square-scope').selectOption(session.scope);
    let dialogs=0;source.on('dialog',async dialog=>{dialogs++;assert.ok(dialog.message().includes(session.scope));await (dialogs===1?dialog.dismiss():dialog.accept())});
    await source.locator('#site-square-dialog button[type="submit"]').click();await delay(150);assert.equal(await viewer.locator('#square-posts .square-post').count(),0);
    await source.locator('#site-square-dialog button[type="submit"]').click();await source.locator('#site-square-dialog').getByText('Public listing posted. This site is now shared in the selected scope.',{exact:true}).waitFor();
    assert.equal(dialogs,2);await viewer.locator('[data-action="square-open-site"]').waitFor({timeout:20000});assert.equal(await viewer.locator('#square-posts').textContent().then(t=>t.includes('beacon-square-site:')),false);
    const screenshot=path.join(directory,'public-site-sharing-dark-390.png');await source.screenshot({path:screenshot,fullPage:true});assert.equal(await source.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    await viewer.locator('[data-action="square-open-site"]').click();await viewer.locator('#peer-site-open').waitFor();assert.match(viewer.url(),/^http:\/\/127\.0\.0\.1:7[4-9][0-9]{2}\/_beacon\/launch/);
    await viewer.locator('#peer-site-open').click();await viewer.locator('h1').filter({hasText:'Public site smoke'}).waitFor();assert.equal(await viewer.evaluate(()=>window.squareSiteLoaded),true);assert.equal(await viewer.evaluate(()=>window.squareCookie),'blocked');
    await source.locator('[data-action="square-stop"]').click();await source.locator('#site-square-dialog').getByText('Public access stopped. Earlier public posts and copies may remain with others.',{exact:true}).waitFor();
    await viewer.reload();assert.equal(await viewer.locator('h1').filter({hasText:'Public site smoke'}).count(),0);
    assert.deepEqual(errors,[]);assert.deepEqual(external,[]);console.log(JSON.stringify({result:'passed',screenshot,checks:['per-site scope dialog','cancel then explicit consent','native signed site listing','separate loopback launcher','unchanged script in sandbox','cookie isolation','stop revokes public read','390px layout']}));
  }catch(error){failure=error;throw error}finally{if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');let timer;try{const code=await Promise.race([done,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error('fixture did not join')),15000))]);if(code!==0&&!failure)throw new Error(output)}finally{clearTimeout(timer)}}
})().catch(error=>{console.error(error);process.exitCode=1});
