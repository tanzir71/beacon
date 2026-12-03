const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  assert.ok(process.env.BEACON_SQUARES_BROWSER_BINARY);const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-squares-smoke-'));
  let output='',exited=false,browser,failure;
  const child=spawn(process.env.BEACON_SQUARES_BROWSER_BINARY,['-test.run=^TestSquaresBrowserApplicationFixture$','-test.v'],{env:{...process.env,BEACON_SQUARES_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',part=>output+=part);child.stderr.on('data',part=>output+=part);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let session;const deadline=Date.now()+20000;
    while(!session){assert.equal(exited,false,output);assert.ok(Date.now()<deadline,'Squares fixture did not start');try{session=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT' && !(error instanceof SyntaxError))throw error;await delay(20)}}
    browser=await chromium.launch({headless:true});const context=await browser.newContext({viewport:{width:390,height:844},colorScheme:'dark'});const external=[],errors=[],origins=new Set([session.source.URL,session.viewer.URL]);
    await context.route('**/*',route=>{if(!origins.has(new URL(route.request().url()).origin)){external.push(route.request().url());return route.abort()}return route.continue()});
    const source=await context.newPage(),viewer=await context.newPage();for(const page of [source,viewer])page.on('pageerror',error=>errors.push(error.message));
    for(const[page,app]of [[source,session.source],[viewer,session.viewer]]){
      await page.goto(app.URL+'/?lang=en#operator='+app.Token);await page.locator('nav a[href="#messages"]').click();await page.getByRole('button',{name:'Public Squares',exact:true}).click();
      await page.locator('#squares-state').filter({hasText:'No public scopes joined.'}).waitFor();
    }
    async function join(page,scope){await page.locator('#square-scope').fill(scope);assert.equal(await page.locator('#square-join-form button').isDisabled(),true);await page.locator('#square-consent').check();await page.locator('#square-join-form button').click();await page.locator('#square-current-title').filter({hasText:scope}).waitFor();await page.locator('#square-body').waitFor();assert.equal(await page.locator('#square-consent').isChecked(),false)}
    await join(source,session.scope);await join(viewer,session.scope);
    await source.locator('#square-body').fill('first scope draft');await join(source,'area:browser-smoke');await source.locator('#square-body').fill('second scope draft');
    await source.locator('#squares-joined').getByRole('button',{name:session.scope,exact:true}).click();assert.equal(await source.locator('#square-body').inputValue(),'first scope draft');
    await source.locator('#language-toggle').click();await source.getByRole('button',{name:'Public scope-e jog din',exact:true}).waitFor();assert.equal(await source.locator('#square-body').inputValue(),'first scope draft');
    await source.locator('#language-toggle').click();await source.getByRole('button',{name:'Join public scope',exact:true}).waitFor();
    await source.locator('#square-body').focus();await source.locator('#square-body').evaluate(element=>element.setSelectionRange(4,4));await delay(2300);
    assert.deepEqual(await source.locator('#square-body').evaluate(element=>({focused:document.activeElement===element,start:element.selectionStart,value:element.value})),{focused:true,start:4,value:'first scope draft'});
    const content='<img src="https://invalid.example/x" onerror="window.squareInjected=1"> public text';
    await source.locator('#square-body').fill(content);await source.locator('#square-send').click();await source.locator('#squares-state').filter({hasText:'Delivery is not confirmed.'}).waitFor();
    await viewer.locator('#square-posts .square-post').getByText(content,{exact:true}).waitFor({timeout:20000});assert.equal(await viewer.locator('#square-posts img').count(),0);assert.equal(await viewer.evaluate(()=>window.squareInjected),undefined);
    await viewer.locator('#square-posts .square-post button:not([data-action])').click();await viewer.locator('#squares-state').filter({hasText:'Author muted.'}).waitFor();assert.equal(await viewer.locator('#square-posts .square-post').count(),0);
    await viewer.locator('#squares-panel summary').click();await viewer.getByRole('button',{name:'Unmute',exact:true}).waitFor();
    // Moving existing conversation controls into the direct view must preserve
    // their actual native message path, not just their appearance.
    await source.locator('#squares-direct').click();await source.locator('#message-peer').fill(session.viewer_key);await source.locator('#conversation-form button').click();await source.locator('#message-compose').waitFor();
    await source.locator('#message-body').fill('Direct conversation still works');await source.locator('#message-send').click();
    await viewer.locator('#squares-direct').click();await viewer.locator('#message-peer').fill(session.source_key);await viewer.locator('#conversation-form button').click();await viewer.locator('#message-list').getByText('Direct conversation still works',{exact:true}).waitFor({timeout:15000});
    await source.locator('#squares-public').click();await source.locator('#squares-joined').getByRole('button',{name:'area:browser-smoke',exact:true}).click();assert.equal(await source.locator('#square-body').inputValue(),'second scope draft');await source.locator('#square-leave').click();
    await source.locator('#square-current-title').filter({hasText:session.scope}).waitFor();
    await source.evaluate(()=>document.fonts.ready);await source.evaluate(()=>scrollTo(0,0));assert.equal(await source.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    const screenshot=path.join(directory,'squares-dark-390.png');await source.screenshot({path:screenshot,fullPage:true});
    await source.locator('#square-leave').click();await source.locator('#squares-joined button').waitFor({state:'detached'});
    await viewer.locator('#squares-public').click();await viewer.locator('#square-leave').click();await viewer.locator('#squares-joined button').waitFor({state:'detached'});
    assert.deepEqual(external,[]);assert.deepEqual(errors,[]);await fs.writeFile(path.join(directory,'passed'),'passed');
    console.log(JSON.stringify({result:'passed',screenshot,checks:['separate public/direct views','explicit public join','scoped drafts','Banglish bindings','focus across refresh','native public post','literal unsafe markup','server mute','direct message still works','leave revocation','390px layout','no external requests']}));
  }catch(error){failure=error;throw error}finally{
    if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');let timer,code;
    try{code=await Promise.race([done,new Promise((resolve,reject)=>{timer=setTimeout(()=>reject(new Error('Squares fixture did not join')),15000)})])}finally{clearTimeout(timer)}
    if(code!==0 && !failure)throw new Error(output);
  }
})().catch(error=>{console.error(error);process.exitCode=1});
