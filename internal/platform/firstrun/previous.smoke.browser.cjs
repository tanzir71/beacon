// One no-JavaScript, read-only first-run import through the real setup owner.
const assert=require('node:assert/strict'),fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process'),{chromium}=require(process.env.BEACON_PLAYWRIGHT||'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-previous-import-'));let browser,output='',exited=false;
  const child=spawn(process.env.BEACON_PREVIOUS_BROWSER_TEST_BINARY,['-test.run=^TestPreviousImportBrowserFixture$','-test.v'],{env:{...process.env,BEACON_PREVIOUS_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',data=>{output+=data;});child.stderr.on('data',data=>{output+=data;});
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code);});});
  const read=async name=>{const deadline=Date.now()+15000;for(;;){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'setup fixture did not publish '+name);try{return JSON.parse(await fs.readFile(path.join(directory,name+'.json'),'utf8'));}catch(error){if(error.code!=='ENOENT')throw error;await delay(20);}}};
  try{
    const session=await read('session'),before=await fs.readFile(session.source),info=await fs.stat(session.source);
    browser=await chromium.launch({headless:true});const context=await browser.newContext({javaScriptEnabled:false,locale:'en-US',viewport:{width:320,height:900},colorScheme:'dark'}),page=await context.newPage();page.setDefaultTimeout(15000);
    await page.goto(session.url);await page.locator('#display-name').fill('Imported owner');await page.locator('#setup-import summary').click();assert.equal(await page.locator('#previous-config').inputValue(),session.source);
    await page.getByRole('button',{name:'Review existing settings',exact:true}).click();await page.locator('#import-review').waitFor();
    assert.equal(await page.locator('#import-review input:checked').count(),0);assert.equal(await page.locator('input[name="import_folder"]:disabled').count(),1);assert.equal((await page.content()).includes('a'.repeat(64)),false,'PIN hash rendered');
    for(const file of [session.state,session.config,session.identity])await assert.rejects(fs.stat(file),{code:'ENOENT'});
    await page.locator('input[name="import_folder"][value="0"]').check();await page.locator('input[name="import_folder"][value="1"]').check();
    for(const name of ['import_appearance','import_sites','import_discovery'])await page.locator(`input[name="${name}"]`).check();
    await page.getByRole('button',{name:'Day',exact:true}).click();assert.equal(await page.locator('input[name="import_sites"]').isChecked(),true);assert.equal(await page.locator('input[name="import_folder"][value="0"]').isChecked(),true);assert.equal(await page.locator('#display-name').inputValue(),'Imported owner');
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false,'320px import review overflow');
    if(process.env.BEACON_SCREENSHOT)await page.locator('#setup-import').screenshot({path:process.env.BEACON_SCREENSHOT});
    await page.getByRole('button',{name:'Start Beacon',exact:true}).click();await page.getByRole('heading',{name:'Beacon is starting',exact:true}).waitFor();
    const completed=await read('completed');assert.equal(completed.sites,1);assert.equal(completed.theme,'dark');assert.equal(completed.source_unchanged,true);assert.deepEqual(await fs.readFile(session.source),before);assert.equal((await fs.stat(session.source)).mtimeMs,info.mtimeMs);
    console.log('PASS no-script first-run import: review/checkbox draft, unavailable folder, hidden PIN hash, separate ports/product IDs, selected appearance/runtime/discovery, actual scanner, unchanged source, 320px');
  }finally{
    if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');assert.equal(await done,0,output);
    assert.equal(path.dirname(directory),path.resolve(os.tmpdir()));assert.ok(path.basename(directory).startsWith('beacon-previous-import-'));await fs.rm(directory,{recursive:true,force:true});
  }
})().catch(error=>{console.error(error);process.exitCode=1;});
