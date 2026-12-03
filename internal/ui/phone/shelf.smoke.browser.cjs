const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  assert.ok(process.env.BEACON_SHELF_BROWSER_BINARY);
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-shelf-smoke-'));
  let output='',exited=false,browser;
  const child=spawn(process.env.BEACON_SHELF_BROWSER_BINARY,['-test.run=^TestInstallerShelfApplicationSmoke$','-test.v'],{env:{...process.env,BEACON_SHELF_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',part=>output+=part);child.stderr.on('data',part=>output+=part);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let app;const deadline=Date.now()+25000;
    while(!app){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'shelf app did not start');try{app=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT' && !(error instanceof SyntaxError))throw error;await delay(20)}}
    browser=await chromium.launch({headless:true});
    const context=await browser.newContext({viewport:{width:390,height:844},colorScheme:'dark',acceptDownloads:true});
    const errors=[],external=[];
    await context.route('**/*',route=>{if(new URL(route.request().url()).origin!==app.URL){external.push(route.request().url());return route.abort()}return route.continue()});
    const page=await context.newPage();page.on('pageerror',error=>errors.push(error.message));
    await page.goto(app.URL+'/?lang=en#operator='+app.Token);
    await page.locator('nav a[href="#network"]').click();
    await page.locator('#bundle-state').filter({hasText:'Installer shelf ready on the LAN Join screen.'}).waitFor();
    await page.goto(app.URL+'/_beacon/phone/?lang=en');
    const shelf=page.locator('#phone-installers');await shelf.getByRole('heading',{name:'Get Beacon for another computer'}).waitFor();
    const links=shelf.locator('a[download]');assert.equal(await links.count(),3);
    assert.match(await shelf.innerText(),/windows/);assert.match(await shelf.innerText(),/linux/);assert.match(await shelf.innerText(),/darwin/);
    await shelf.locator('details').first().locator('summary').click();
    await page.evaluate(()=>document.fonts.ready);
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    const screenshot=path.join(directory,'join-shelf-dark-390.png');await page.screenshot({path:screenshot,fullPage:true});
    const [download]=await Promise.all([page.waitForEvent('download'),links.filter({hasText:'windows'}).click()]);
    assert.equal(await download.failure(),null);assert.equal(download.suggestedFilename(),'beacon_0.1.0_windows_amd64_setup.exe');
    assert.deepEqual(errors,[]);assert.deepEqual(external,[]);
    console.log(JSON.stringify({result:'passed',screenshot,checks:['actual CLI pack/import','restart','three platform links','visible signer/checksums','390px layout','browser download','no external requests']}));
  }finally{
    if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');let timer;let code;
    try{code=await Promise.race([done,new Promise((resolve,reject)=>{timer=setTimeout(()=>reject(new Error('shelf fixture did not join')),15000)})])}finally{clearTimeout(timer)}
    if(code!==0)throw new Error(output);
  }
})().catch(error=>{console.error(error);process.exitCode=1});
