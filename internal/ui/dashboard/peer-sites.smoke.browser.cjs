const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {spawn} = require('node:child_process');
const {chromium} = require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay = ms => new Promise(resolve => setTimeout(resolve,ms));
(async () => {
  assert.ok(process.env.BEACON_PEER_SITE_BROWSER_BINARY);
  const directory = await fs.mkdtemp(path.join(os.tmpdir(),'beacon-peer-sites-smoke-'));
  let browser, output='', exited=false;
  const child=spawn(process.env.BEACON_PEER_SITE_BROWSER_BINARY,['-test.run=^TestPeerSiteBrowserApplicationFixture$','-test.v'],{env:{...process.env,BEACON_PEER_SITE_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',chunk=>output+=chunk);child.stderr.on('data',chunk=>output+=chunk);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try {
    let app;const deadline=Date.now()+25000;
    while(!app){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'fixture did not start');try{app=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT')throw error;await delay(20)}}
    browser=await chromium.launch({headless:true});
    const context=await browser.newContext({viewport:{width:1280,height:900},colorScheme:'dark'});
    const errors=[],requests=[],external=[];
    context.on('page',page=>page.on('pageerror',error=>errors.push(error.message)));
    context.on('request',request=>requests.push(request));
    await context.route('**/*',route=>{const url=new URL(route.request().url());if(!['127.0.0.1',new URL(app.URL).hostname,new URL(app.Remote.URL).hostname].includes(url.hostname)){external.push(url.href);return route.abort()}return route.continue()});
    const host=await context.newPage();
    await host.goto(app.Remote.URL+'/?lang=en#operator='+app.Remote.Token);
    await host.locator('nav a[href="#sites"]').click();
    const card=host.locator('.app-card').filter({has:host.locator('a[data-app-link][href="/remote-demo/"]')});
    await card.locator('.card-actions-toggle').click();
    host.once('dialog',dialog=>dialog.accept());
    await card.getByRole('button',{name:'Share with contacts for this session',exact:true}).click();
    await host.waitForFunction(()=>window.beaconPeerSites && document.querySelector('#peer-sites'));
    const viewer=await context.newPage();
    await viewer.goto(app.URL+'/?lang=en#operator='+app.Token);
    await viewer.locator('nav a[href="#sites"]').click();
    await viewer.locator('#remote-site-peer').selectOption(app.RemoteKey);
    await viewer.locator('#remote-site-browse').click();
    const offer=viewer.locator('#remote-site-catalog [data-slug="remote-demo"]');
    await offer.getByRole('button',{name:'Open site',exact:true}).click();
    await viewer.waitForURL(url=>url.pathname==='/_beacon/launch');
    assert.ok(Number(new URL(viewer.url()).port)>=7400 && Number(new URL(viewer.url()).port)<=7999);
    await viewer.setViewportSize({width:390,height:844});
    await viewer.locator('#peer-site-open').waitFor();
    assert.match(await viewer.locator('body').innerText(),/Live site/);
    assert.match(await viewer.locator('code').innerText(),new RegExp(app.RemoteKey));
    await viewer.evaluate(()=>document.fonts.ready);
    assert.equal(await viewer.evaluate(()=>document.fonts.check('15px "Anek Latin"')),true);
    assert.equal(await viewer.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    const screenshot=path.join(directory,'launcher-dark-390.png');await viewer.screenshot({path:screenshot,fullPage:true});
    await viewer.locator('#peer-site-open').click();
    await viewer.getByRole('heading',{name:'Remote origin demo'}).waitFor();
    assert.equal(await viewer.evaluate(()=>window.peerSiteLoaded),true);
    assert.equal(await viewer.evaluate(()=>{try{localStorage.getItem('beacon.operator');return false}catch(error){return error.name==='SecurityError'}}),true,'sandbox origin retained local storage authority');
    await viewer.setViewportSize({width:1280,height:900});
    await viewer.goto(app.URL+'/?lang=en#home');
    await viewer.locator('#home-remote-sites [data-slug="remote-demo"]').waitFor();
    assert.match(await viewer.locator('#home-remote-sites').innerText(),/Live site/);
    const hostMenu=host.locator('.app-card .card-actions-toggle');
    if(await hostMenu.getAttribute('aria-expanded')!=='true')await hostMenu.click();
    await host.getByRole('button',{name:'Stop sharing with contacts',exact:true}).click();
    await viewer.locator('nav a[href="#sites"]').click();
    const known=viewer.locator('#remote-sites-known [data-slug="remote-demo"]');
    await known.getByRole('button',{name:'Open site',exact:true}).click();
    await viewer.waitForFunction(()=>document.querySelector('#remote-sites-known')?.textContent.includes('not reachable'));
    assert.equal(await viewer.locator('#home-remote-sites').isVisible(),false);
    const parentOrigins=[new URL(app.URL).origin,new URL(app.Remote.URL).origin];
    for(const request of requests){if(!parentOrigins.includes(new URL(request.url()).origin))assert.equal(request.headers()['x-beacon-operator'],undefined,'operator capability reached gateway')}
    assert.deepEqual(external,[]);assert.deepEqual(errors,[]);
    console.log(JSON.stringify({result:'passed',screenshot,checks:['UI share','browse','live launcher','separate gateway origin','sandbox storage refusal','Home reload freshness','revocation','no external requests','no operator forwarding']}));
  } finally {
    if(browser)await browser.close();
    await fs.writeFile(path.join(directory,'stop'),'stop');
    let joinTimer;const joinDeadline=new Promise((resolve,reject)=>{joinTimer=setTimeout(()=>reject(new Error('fixture did not join')),15000)});
    let code;try{code=await Promise.race([done,joinDeadline])}finally{clearTimeout(joinTimer)}
    if(code!==0)throw new Error(output);
  }
})().catch(error=>{console.error(error);process.exitCode=1});
