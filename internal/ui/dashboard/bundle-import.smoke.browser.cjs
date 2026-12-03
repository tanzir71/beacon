const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const os=require('node:os');
const crypto=require('node:crypto');
const {spawn}=require('node:child_process');
const {chromium}=require(process.env.BEACON_PLAYWRIGHT || 'playwright');
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
(async()=>{
  const directory=await fs.mkdtemp(path.join(os.tmpdir(),'beacon-import-smoke-'));
  let output='',exited=false,browser;
  const child=spawn(process.env.BEACON_BUNDLE_BROWSER_TEST_BINARY,['-test.run=^TestContactsBrowserApplicationFixture$','-test.v'],{windowsHide:true,env:{...process.env,BEACON_CONTACTS_BROWSER_DIRECTORY:directory},stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',chunk=>output+=chunk);child.stderr.on('data',chunk=>output+=chunk);
  const done=new Promise((resolve,reject)=>{child.on('error',reject);child.on('exit',code=>{exited=true;resolve(code)})});
  try{
    let apps;const start=Date.now()+25000;
    while(!apps){assert.equal(exited,false,output);assert.ok(Date.now()<start,'fixture startup');try{apps=JSON.parse(await fs.readFile(path.join(directory,'session.json'),'utf8'))}catch(error){if(error.code!=='ENOENT')throw error;await delay(20)}}
    const read=async(app,route)=>{const response=await fetch(app.URL+route,{headers:{'X-Beacon-Operator':app.Token}});assert.equal(response.status,200);return response.json()};
    const post=async(app,route,body)=>{const status=await read(app,'/_beacon/api/status');const response=await fetch(app.URL+route,{method:'POST',headers:{'Content-Type':'application/json','X-Beacon-Operator':app.Token,'X-Beacon-CSRF':status.csrf_token,Origin:app.URL},body:JSON.stringify(body)});const wire=await response.text();assert.ok(response.ok,wire);return wire?JSON.parse(wire):null};
    const waitJob=async(app,id)=>{const deadline=Date.now()+30000;for(;;){const job=await read(app,'/_beacon/api/bundle/jobs/'+id);if(['completed','failed','canceled'].includes(job.state)){assert.equal(job.state,'completed',JSON.stringify(job));return job}assert.ok(Date.now()<deadline,'job completion');await delay(20)}};
    for(const app of [apps.a,apps.b])await post(app,'/_beacon/api/network/paths',{mode:'internet'});
    for(const app of [apps.a,apps.b]){const deadline=Date.now()+10000;for(;;){const paths=await read(app,'/_beacon/api/network/paths');if(paths.policy.mode==='internet' && !paths.lan.running)break;assert.ok(Date.now()<deadline,'saved offline policy did not become active');await delay(25)}}
    const sender=(await read(apps.a,'/_beacon/api/people')).identity.public_key, recipient=(await read(apps.b,'/_beacon/api/people')).identity.public_key;
    const bodies=[];for(let n=0;n<6;n++){const body=crypto.randomBytes(3000).toString('base64');bodies.push(body);await post(apps.a,'/_beacon/api/messages',{recipient,body})}
    const phrase='  public browser import smoke passphrase  ';
    const exported=await post(apps.a,'/_beacon/api/bundle/export',{messages:true,address_book:true,passphrase:phrase});
    const job=await waitJob(apps.a,exported.id), facts=await read(apps.a,'/_beacon/api/bundle');
    const chunks=[];for(let offset=0;offset<job.result.bytes;){const size=Math.min(facts.max_chunk_bytes,job.result.bytes-offset), chunk=await read(apps.a,`/_beacon/api/bundle/jobs/${job.id}/chunk?offset=${offset}&size=${size}`);assert.equal(chunk.total,job.result.bytes);const bytes=Buffer.from(chunk.data,'base64');assert.equal(bytes.length,size);chunks.push(bytes);offset+=size}
    const archive=Buffer.concat(chunks);assert.ok(archive.length>facts.max_upload_chunk_bytes,'fixture must span upload chunks');assert.equal(archive.includes(Buffer.from(bodies[0])),false);
    const before=await read(apps.a,'/_beacon/api/messages?peer='+recipient);assert.equal(before.messages.length,6);assert.ok(before.messages.every(message=>message.status==='queued'),'fixture already delivered before import');
    const unauthorized=await fetch(apps.b.URL+'/_beacon/api/bundle/upload',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({size:archive.length,passphrase:phrase})});assert.equal(unauthorized.status,403);
    browser=await chromium.launch({headless:true});const context=await browser.newContext({viewport:{width:320,height:1000},colorScheme:'dark'});
    const errors=[],external=[],uploads=[];
    context.on('page',page=>page.on('pageerror',error=>errors.push(error.message)));
    await context.route('**/*',route=>{if(!['127.0.0.1',new URL(apps.b.URL).hostname].includes(new URL(route.request().url()).hostname)){external.push(route.request().url());return route.abort()}return route.continue()});
    context.on('request',request=>{if(new URL(request.url()).pathname==='/_beacon/api/bundle/upload/chunk')uploads.push(request)});
    const page=await context.newPage();page.setDefaultTimeout(15000);
    await page.goto(apps.b.URL+'/?lang=en#operator='+apps.b.Token);await page.locator('nav a[href="#network"]').click();await page.locator('#bundle-import:enabled').waitFor();
    const importFile=async()=>{await page.locator('#bundle-file').setInputFiles({name:'carried-file.age',mimeType:'application/octet-stream',buffer:archive});await page.locator('#bundle-import-passphrase').fill(phrase);await page.locator('#bundle-import').click();await page.waitForFunction(()=>document.querySelector('#bundle-state').textContent.includes('File import finished.'));await page.locator('#bundle-import:enabled').waitFor()};
    await importFile();let current=await read(apps.b,'/_beacon/api/bundle/jobs/current');assert.equal(current.state,'completed');assert.equal(current.result.events.processed,6);
    const arrived=await read(apps.b,'/_beacon/api/messages?peer='+sender);assert.deepEqual(arrived.messages.map(message=>message.body).sort(),bodies.slice().sort());
    await importFile();current=await read(apps.b,'/_beacon/api/bundle/jobs/current');assert.equal(current.result.already_imported,true);assert.equal((await read(apps.b,'/_beacon/api/messages?peer='+sender)).messages.length,6);
    assert.ok((await read(apps.a,'/_beacon/api/messages?peer='+recipient)).messages.every(message=>message.status==='queued'),'import fabricated sender confirmation');
    for(const request of uploads){const value=request.postDataJSON();assert.ok(Buffer.from(value.data,'base64').length<=facts.max_upload_chunk_bytes);assert.ok(request.postDataBuffer().length<40*1024);assert.ok(request.headers()['x-beacon-csrf']);assert.equal('archive_path' in value,false)}
    assert.ok(uploads.length>=4);assert.equal(await page.locator('#bundle-import-passphrase').inputValue(),'');assert.equal(await page.locator('#bundle-file').inputValue(),'');assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    assert.equal(await page.evaluate(phrase=>Object.values(localStorage).some(v=>v.includes(phrase)) || Object.values(sessionStorage).some(v=>v.includes(phrase)),phrase),false);
    const screenshot=path.join(directory,'bundle-import-dark-320.png');await page.locator('#network-bundles').screenshot({path:screenshot});
    assert.deepEqual(errors,[]);assert.deepEqual(external,[]);console.log(JSON.stringify({result:'passed',encryptedBytes:archive.length,uploadChunks:uploads.length,recipientMessages:arrived.messages.length,duplicateImport:true,sourceStillQueued:true,screenshot}));
  }finally{
    if(browser)await browser.close();await fs.writeFile(path.join(directory,'stop'),'stop');let timer;
    try{assert.equal(await Promise.race([done,new Promise((resolve,reject)=>{timer=setTimeout(()=>reject(new Error('fixture did not join')),15000)})]),0,output)}finally{clearTimeout(timer)}
  }
})().catch(error=>{console.error(error);process.exitCode=1});
