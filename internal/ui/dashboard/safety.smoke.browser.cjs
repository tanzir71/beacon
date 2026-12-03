const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  assert.ok(process.env.BEACON_SAFETY_BROWSER_BINARY);const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-safety-smoke-'));
  let output='',exited=false,browser,failure;
  const child=spawn(process.env.BEACON_SAFETY_BROWSER_BINARY,['-test.run=^TestSafetyBrowserApplicationFixture$','-test.v'],{env:{...process.env,BEACON_SAFETY_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',part=>output+=part);child.stderr.on('data',part=>output+=part);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let app;const deadline=Date.now()+20000;
    while(!app){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'Safety fixture did not start');try{app=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT' && !(error instanceof SyntaxError))throw error;await delay(20)}}
    browser=await chromium.launch({headless:true});const context=await browser.newContext({viewport:{width:390,height:844},colorScheme:'dark'});const external=[],errors=[];
    await context.route('**/*',route=>{if(new URL(route.request().url()).origin!==app.URL){external.push(route.request().url());return route.abort()}return route.continue()});
    const page=await context.newPage();page.on('pageerror',error=>errors.push(error.message));
    await page.goto(app.URL+'/?lang=en#operator='+app.Token);await page.locator('nav a[href="#safety"]').click();
    await page.locator('#safety-state').filter({hasText:'Local Safety controls are ready.'}).waitFor();
    await page.getByRole('heading',{name:'What your provider can see',exact:true}).waitFor();
    assert.match(await page.locator('#area-safety').innerText(),/Site files and configuration/);
    await page.getByRole('button',{name:'Turn cautious mode on',exact:true}).click();
    await page.locator('#safety-cautious-state').filter({hasText:'Saved choice: on. Active policy: on.'}).waitFor();
    await page.getByRole('button',{name:'Turn cautious mode off',exact:true}).click();
    await page.locator('#safety-cautious-state').filter({hasText:'Saved choice: off. Active policy: off.'}).waitFor();
    await page.locator('#safety-backup').click();await page.locator('#safety-code').waitFor();assert.equal((await page.locator('#safety-code').inputValue()).length,63);
    await page.getByRole('button',{name:'Hide code',exact:true}).click();assert.equal(await page.locator('#safety-code').inputValue(),'');
    await page.locator('#safety-confirmation').fill('wrong');assert.equal(await page.locator('#safety-wipe').isDisabled(),true);
    await page.evaluate(()=>document.fonts.ready);assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    await page.evaluate(()=>scrollTo(0,0));const screenshot=path.join(directory,'safety-dark-390.png');await page.screenshot({path:screenshot,fullPage:true});
    await page.locator('#safety-confirmation').fill('WIPE BEACON');await page.locator('#safety-wipe').click();
    await page.locator('#safety-state').filter({hasText:'were removed. Beacon is closing.'}).waitFor({timeout:15000});
    const stopped=Date.now()+10000;while(true){assert.ok(Date.now()<stopped,'main did not stop after wipe');try{await fs.stat(path.join(directory,'completed'));break}catch(error){if(error.code!=='ENOENT')throw error;await delay(20)}}
    assert.deepEqual(external,[]);assert.deepEqual(errors,[]);
    console.log(JSON.stringify({result:'passed',screenshot,checks:['lazy Safety','saved/active cautious on/off','provider disclosures','runtime recovery code','secret hiding','typed confirmation','verified wipe receipt','real main exit','keys/databases absent','source/config/unrelated file preserved','390px layout','no external requests']}));
  }catch(error){failure=error;throw error}finally{
    if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');let timer,code;
    try{code=await Promise.race([done,new Promise((resolve,reject)=>{timer=setTimeout(()=>reject(new Error('Safety fixture did not join')),15000)})])}finally{clearTimeout(timer)}
    if(code!==0 && !failure)throw new Error(output);
  }
})().catch(error=>{console.error(error);process.exitCode=1});
