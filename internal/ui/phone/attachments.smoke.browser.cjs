// One phone browser file flow through two real command-owned applications.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const os=require('node:os');
const path=require('node:path');
const {spawn,execFileSync}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT||'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-phone-files-'));
  let browser,output='',exited=false;
  const child=spawn(process.env.BEACON_PHONE_BROWSER_TEST_BINARY,['-test.run=^TestPhoneBrowserApplicationFixture$','-test.v'],{env:{...process.env,BEACON_PHONE_BROWSER_DIRECTORY:directory},windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',data=>{output+=data;});child.stderr.on('data',data=>{output+=data;});
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code);});});
  try{
    let app;const ready=Date.now()+25000;
    while(!app){assert.equal(exited,false,output);assert.ok(Date.now()<ready,'phone applications did not start');try{app=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'));}catch(error){if(error.code!=='ENOENT')throw error;await delay(20);}}
    const cli=(target,...args)=>JSON.parse(execFileSync(process.env.BEACON_DELIVERY_COMMAND_BINARY,['--lang','en',...args,'--state',target.State],{encoding:'utf8',windowsHide:true,timeout:15000}));
    browser=await chromium.launch({headless:true});
    const errors=[];
    const join=async(name)=>{
      const invitation=cli(app,'people','phone-invite');
      const context=await browser.newContext({viewport:{width:320,height:900},colorScheme:'dark',isMobile:true,hasTouch:true,acceptDownloads:true});
      const page=await context.newPage();page.setDefaultTimeout(15000);page.on('pageerror',error=>errors.push(String(error)));
      await page.goto(invitation.text);await page.locator('#phone-name').fill(name);await page.locator('#phone-start').click();await page.locator('#phone-joined').waitFor({state:'visible'});
      assert.ok((await page.locator('#phone-disclosure').textContent()).includes('messages and files'));
      const key=await page.locator('#phone-key').textContent(), origin=new URL(invitation.text).origin;
      assert.match(key,/^[a-f0-9]{64}$/);return{context,page,key,origin};
    };
    const phone=await join('File phone');
    await phone.page.locator(`[data-peer="${app.RemoteKey}"]`).click();
    assert.notEqual(await phone.page.locator('#phone-chat-title').textContent(),cli(app.Remote,'people','identity').peer_id,'transport identifier shown as a person name');
    await phone.page.waitForFunction(()=>!document.querySelector('#phone-files').disabled);
    const bytes=Buffer.alloc(65041);for(let i=0;i<bytes.length;i++)bytes[i]=(i*11+Math.floor(i/16384))%256;
    await phone.page.locator('#phone-files').setInputFiles({name:'phone-π.bin',mimeType:'application/octet-stream',buffer:bytes});await phone.page.locator('#phone-send').click();
    const arriving=Date.now()+10000;let sent;
    while(!sent){sent=cli(app.Remote,'messages','list','--peer',phone.key).messages.find(message=>message.attachments?.[0]?.name==='phone-π.bin');assert.ok(Date.now()<arriving,'phone file reference did not arrive');if(!sent)await delay(30);}
    assert.equal(sent.body,'');cli(app.Remote,'messages','files','receive',sent.id,sent.attachments[0].id);
    const received=Date.now()+10000;
    while(cli(app.Remote,'messages','files','status').job?.state!=='complete'){assert.ok(Date.now()<received,'native phone upload did not complete');await delay(30);}
    assert.deepEqual(Buffer.from(cli(app.Remote,'messages','files','read',sent.id,sent.attachments[0].id).data,'base64'),bytes);
    const reply=Buffer.alloc(83821);for(let i=0;i<reply.length;i++)reply[i]=(i*17+Math.floor(i/16384)+31)%256;
    const source=path.join(directory,'reply-π.bin');await fs.writeFile(source,reply);
    const message=cli(app.Remote,'messages','files','send',source,'--to',phone.key);
    const button=phone.page.locator(`[data-file-message="${message.id}"]`);await button.waitFor();await button.click();
    await phone.page.waitForFunction(id=>[...document.querySelectorAll('[data-file-message]')].some(button=>button.dataset.fileMessage===id&&button.textContent==='Save file'),message.id);
    const downloading=phone.page.waitForEvent('download');await button.click();const download=await downloading;
    assert.equal(download.suggestedFilename(),'reply-π.bin');assert.deepEqual(await fs.readFile(await download.path()),reply);
    assert.equal(await phone.page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false,'320px phone overflow');
    if(process.env.BEACON_SCREENSHOT)await phone.page.screenshot({path:process.env.BEACON_SCREENSHOT,fullPage:true});
    const other=await join('Other phone');
    const session=await(await other.page.request.get(other.origin+'/_beacon/phone/api/session')).json();
    const denied=await other.page.request.post(other.origin+'/_beacon/phone/api/files/download',{headers:{Origin:other.origin,'X-Beacon-Phone-CSRF':session.csrf_token},data:{message:message.id,attachment:message.attachments[0].id}});
    assert.equal(denied.status(),503,'different valid phone selected a private file');
    const cookies=await phone.context.cookies(), cookie=cookies.find(cookie=>cookie.name==='beacon_phone');assert.ok(cookie?.httpOnly);
    const locked=await phone.page.request.get(phone.origin+'/_beacon/api/attachments',{headers:{Cookie:'beacon_phone='+cookie.value}});assert.equal(locked.status(),401,'phone cookie unlocked the site PIN gate');
    const login=await phone.page.request.post(phone.origin+'/_beacon/login',{form:{pin:'123456',return_to:'/'},maxRedirects:0});assert.equal(login.status(),303,'fixture site PIN was not accepted');
    const pinCookie=(await phone.context.cookies()).find(cookie=>cookie.name==='beacon_session');assert.ok(pinCookie,'site PIN session missing');
    const desktop=await phone.page.request.get(phone.origin+'/_beacon/api/attachments',{headers:{Cookie:'beacon_phone='+cookie.value+'; beacon_session='+pinCookie.value}});assert.equal(desktop.status(),403,'phone plus site PIN granted desktop file authority');
    const hostileClear=await phone.page.request.post(phone.origin+'/_beacon/api/attachments/clear-hosted',{headers:{Origin:phone.origin},data:{public_key:other.key,confirmed:true}});assert.equal(hostileClear.status(),403,'phone plus PIN gained host cleanup');
    await phone.page.locator('#phone-file-clear-confirm').check();await phone.page.locator('#phone-file-clear').click();
    const cleared=Date.now()+5000;
    while((await(await phone.page.request.get(phone.origin+'/_beacon/phone/api/files')).json()).files!==0){assert.ok(Date.now()<cleared,'phone file quota not reclaimed');await delay(30);}
    assert.equal((await(await phone.page.request.get(phone.origin+'/_beacon/phone/api/messages?peer='+app.RemoteKey)).json()).messages.length,2,'phone cleanup deleted chat');
    const ownSession=await(await phone.page.request.get(phone.origin+'/_beacon/phone/api/session')).json();
    const stage=async(target,csrf,name,data)=>{const response=await target.page.request.post(target.origin+'/_beacon/phone/api/files/upload?name='+encodeURIComponent(name),{headers:{Origin:target.origin,'X-Beacon-Phone-CSRF':csrf,'Content-Type':'application/octet-stream'},data});assert.equal(response.status(),201);};
    const otherBytes=Buffer.from('another phone keeps these bytes'), rootBytes=Buffer.from('operator root keeps these bytes');
    await stage(phone,ownSession.csrf_token,'host-cleanup.bin',bytes);await stage(other,session.csrf_token,'other-kept.bin',otherBytes);
    const rootSource=path.join(directory,'root-kept.bin');await fs.writeFile(rootSource,rootBytes);cli(app,'messages','files','send',rootSource,'--to',app.RemoteKey);
    await phone.page.locator('#phone-account').click();await phone.page.locator('#phone-leave').click();await phone.page.locator('#phone-join').waitFor({state:'visible'});
    assert.equal((await phone.page.request.get(phone.origin+'/_beacon/phone/api/files',{headers:{Cookie:'beacon_phone='+cookie.value}})).status(),401,'revoked cookie retained file access');
    const operatorContext=await browser.newContext({viewport:{width:320,height:900},colorScheme:'dark'}), operator=await operatorContext.newPage();operator.setDefaultTimeout(15000);operator.on('pageerror',error=>errors.push(String(error)));
    await operator.goto(app.URL+'/?lang=en#operator='+app.Token);await operator.locator('nav a[href="#people"]').click();
    const card=operator.locator(`[data-phone="${phone.key}"]`), clear=card.locator('[data-clear-phone]');
    await card.waitFor();await operator.waitForFunction(key=>document.querySelector(`[data-phone="${key}"]`)?.textContent.includes('Current sessions: 0'),phone.key);
    assert.equal(await clear.isDisabled(),true,'host cleanup lacked confirmation');
    const rootStatus=await(await operator.request.get(app.URL+'/_beacon/api/status',{headers:{'X-Beacon-Operator':app.Token}})).json();
    const unconfirmed=await operator.request.post(app.URL+'/_beacon/api/attachments/clear-hosted',{headers:{Origin:app.URL,'X-Beacon-Operator':app.Token,'X-Beacon-CSRF':rootStatus.csrf_token},data:{public_key:phone.key,confirmed:false}});assert.equal(unconfirmed.status(),400,'host cleanup accepted false confirmation');
    await card.locator('.phone-file-confirm input').check();await clear.click();
    const hostCleared=Date.now()+5000;let facts;
    do{facts=cli(app,'messages','files','status');assert.ok(Date.now()<hostCleared,'host UI did not reclaim revoked-phone quota');if(facts.hosted.find(p=>p.public_key===phone.key).files)await delay(30);}while(facts.hosted.find(p=>p.public_key===phone.key).files);
    assert.equal(facts.bytes,rootBytes.length);assert.equal(facts.hosted.find(p=>p.public_key===other.key).bytes,otherBytes.length);
    assert.equal(await operator.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false,'320px host cleanup overflow');
    if(process.env.BEACON_HOSTED_SCREENSHOT)await operator.locator('#joined-phones').screenshot({path:process.env.BEACON_HOSTED_SCREENSHOT});
    const cliCleared=cli(app,'messages','files','clear','--phone',other.key,'--confirm','remove-files');assert.equal(cliCleared.phone,other.key);
    facts=cli(app,'messages','files','status');assert.equal(facts.pool_bytes,rootBytes.length);assert.equal((await(await other.page.request.get(other.origin+'/_beacon/phone/api/files')).json()).files,0);assert.equal((await other.page.request.get(other.origin+'/_beacon/phone/api/session')).status(),200,'CLI cleanup revoked phone session');
    assert.deepEqual(errors,[]);
    console.log('PASS actual-main phone/native file flow; confirmed operator cleanup of revoked phone at 320px; CLI phone selector; other-phone/root data and session preservation; phone/PIN denial');
  }finally{
    if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');assert.equal(await done,0,output);
    assert.equal(path.dirname(directory),path.resolve(os.tmpdir()));assert.ok(path.basename(directory).startsWith('beacon-phone-files-'));await fs.rm(directory,{recursive:true,force:true});
  }
})().catch(error=>{console.error(error);process.exitCode=1;});
