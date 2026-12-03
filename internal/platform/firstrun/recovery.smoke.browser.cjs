const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  assert.ok(process.env.BEACON_RECOVERY_BROWSER_BINARY);
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-recovery-smoke-'));
  let output='',exited=false,browser,failure,step='starting fixture';
  const child=spawn(process.env.BEACON_RECOVERY_BROWSER_BINARY,['-test.run=^TestRecoveryBrowserFixture$','-test.v'],{env:{...process.env,BEACON_RECOVERY_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',part=>output+=part);child.stderr.on('data',part=>output+=part);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let session;const deadline=Date.now()+20000;
    while(!session){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'recovery fixture did not start');try{session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT' && !(error instanceof SyntaxError))throw error;await delay(20)}}
    browser=await chromium.launch({headless:true});
    const context=await browser.newContext({viewport:{width:390,height:844},colorScheme:'dark'});
    const origins=new Set(Object.values(session).map(url=>new URL(url).origin)),external=[],errors=[];
    await context.route('**/*',route=>{if(!origins.has(new URL(route.request().url()).origin)){external.push(route.request().url());return route.abort()}return route.continue()});
    context.on('page',page=>page.on('pageerror',error=>errors.push(error.message)));
    step='opening private setup';const first=await context.newPage();await first.goto(session.first+'?lang=en');
    assert.equal(await first.locator('#recovery-code').count(),0);
    step='expanding recovery controls';await first.locator('#setup-recovery summary').click();
    step='creating recovery code';
    const [backupResponse]=await Promise.all([first.waitForResponse(response=>response.request().method()==='POST'),first.getByRole('button',{name:'Create or show my recovery code',exact:true}).click()]);
    assert.equal(new URL(backupResponse.url()).pathname.split('/').pop(),'backup');
    if(backupResponse.status()!==200)throw new Error('Backup returned HTTP '+backupResponse.status()+'; request Origin='+backupResponse.request().headers().origin);
    await first.locator('#recovery-code').waitFor();
    const code=await first.locator('#recovery-code').inputValue();assert.equal(code.length,63);assert.ok(code.startsWith('nsec1'));
    await first.evaluate(()=>document.fonts.ready);assert.equal(await first.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    const screenshot=path.join(directory,'recovery-dark-390-redacted.png');await first.screenshot({path:screenshot,fullPage:true,mask:[first.locator('#recovery-code')]});
    const second=await context.newPage();await second.goto(session.second+'?lang=en');await second.locator('#setup-recovery summary').click();
    await second.locator('#restore-code').fill(code);await second.getByRole('button',{name:'Restore this identity',exact:true}).click();
    await second.getByRole('status').filter({hasText:'Identity restored.'}).waitFor();
    assert.equal(await second.locator('#restore-code').inputValue(),'');assert.equal((await second.locator('body').innerText()).includes(code),false);assert.equal(second.url().includes(code),false);
    await first.locator('#display-name').fill('First recovery');await first.getByRole('button',{name:'Start Beacon',exact:true}).click();
    await first.getByRole('heading',{name:'Beacon is starting',exact:true}).waitFor();
    await second.locator('#display-name').fill('Restored recovery');await second.getByRole('button',{name:'Start Beacon',exact:true}).click();
    await second.getByRole('heading',{name:'Beacon is starting',exact:true}).waitFor();
    assert.deepEqual(external,[]);assert.deepEqual(errors,[]);
    await fs.writeFile(path.join(directory,'success'),'success');
    console.log(JSON.stringify({result:'passed',screenshot,checks:['explicit first-run backup','private capability URL','no secret on initial GET','fresh-install restore','secret input cleared','both setups complete','same event/peer identities','390px layout','no external requests']}));
  }catch(error){failure=error;console.error('Recovery smoke step: '+step);throw error}finally{
    if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');let timer,code;
    try{code=await Promise.race([done,new Promise((resolve,reject)=>{timer=setTimeout(()=>reject(new Error('recovery fixture did not join')),15000)})])}finally{clearTimeout(timer)}
    if(code!==0 && !failure)throw new Error(output);
  }
})().catch(error=>{console.error(error);process.exitCode=1});
