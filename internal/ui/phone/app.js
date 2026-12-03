(() => {
  const copy = JSON.parse(document.querySelector('#phone-copy').content.textContent);
  const element = id => document.getElementById('phone-' + id);
  const form = element('join'), joined = element('joined'), name = element('name'), start = element('start');
  const leave = element('leave'), status = element('status'), body = element('body'), send = element('send');
  const list = element('message-list'), people = element('people');
  const fileInput = element('files');
  let files = [], fileFacts, fileUpload, fileDownload, fileActing = false, fileNote = '';
  let token = new URLSearchParams(location.hash.slice(1)).get('join') || '';
  history.replaceState(null, '', location.pathname + location.search);
  let session, busy = false, sending = false, peers = [], selected = '', view = 'reachable', timer, controller, version = 0, snapshot = '';
  let observedAt = 0, observedHere = 0;
  const serverNow = () => observedAt + (performance.now()-observedHere)/1000;
  const validKey = key => /^[a-f0-9]{64}$/.test(key);
  const endpoint = name => '/_beacon/phone/api/' + name;
  async function request(path, payload, signal) {
    const timeout = new AbortController();
    const handle = setTimeout(() => timeout.abort(), 8000);
    try {
      const response = await fetch(endpoint(path), {credentials:'same-origin',cache:'no-store',redirect:'error',signal:signal ? AbortSignal.any([signal,timeout.signal]) : timeout.signal,
        ...(payload === undefined ? {} : {method:'POST',headers:{'Content-Type':'application/json','X-Beacon-Phone-CSRF':session?.csrf_token || ''},body:JSON.stringify(payload)})});
      if (!response.ok) {
        const error = new Error((await response.text()).trim() || copy.errorSession);
        error.status = response.status;throw error;
      }
      return response.status === 204 ? undefined : response.json();
    } finally { clearTimeout(handle); }
  }
  function clearSession() {
    fileUpload?.controller.abort(); fileDownload?.abort(); fileUpload = fileDownload = fileFacts = undefined; files = []; fileActing = false; sending = false; fileInput.value = ''; fileNote = '';
    session = undefined;token = '';selected = '';peers = [];snapshot = '';version++;
    clearTimeout(timer);controller?.abort();joined.hidden = true;form.hidden = false;element('intro').hidden = false;
    people.replaceChildren();delete people.dataset.snapshot;list.replaceChildren();body.value = '';element('key').textContent = '';element('identity').textContent = '';
  }
  function render(value) {
    if (!value?.identity || !validKey(value.identity.public_key) || typeof value.identity.name !== 'string' || !Number.isSafeInteger(value.expires_at) || !Number.isSafeInteger(value.observed_at) || value.expires_at <= value.observed_at || !/^[A-Za-z0-9_-]{43}$/.test(value.csrf_token)) throw new Error(copy.errorSession);
    session = value;form.hidden = true;joined.hidden = false;element('intro').hidden = true;
    element('identity').textContent = copy.joined.replace('{0}', value.identity.name);
    element('key').textContent = value.identity.public_key;
    status.textContent = '';show('reachable');
  }
  function lock(value) {busy = value;start.disabled = value || !/^[A-Za-z0-9_-]{43}$/.test(token);name.disabled = leave.disabled = value;}
  function show(next, peer) {
    if (peer !== undefined && peer !== selected) {selected = peer;body.value = '';files = [];fileInput.value = '';snapshot = '';element('send-state').textContent = '';list.replaceChildren();}
    view = next;
    for (const id of ['reachable','chat','profile']) element(id).hidden = id !== view;
    for (const [id,target] of [['home','reachable'],['conversations','chat'],['account','profile']]) element(id).setAttribute('aria-current',target === view ? 'page' : 'false');
    refresh();
  }
  function peerName(peer) {return peer?.name || peer?.public_key.slice(0,12) || copy.computer;}
  function peerPath(peer) {return peer?.on_computer ? copy.computer : ['beacon','internet'].includes(peer?.path) && Number.isSafeInteger(peer.expires_at) && peer.expires_at > serverNow() ? copy['path-'+peer.path] : copy.noPath;}
  function renderPeers() {
    const current = JSON.stringify(peers.map(peer => [peer,peerPath(peer)]));
    if (people.dataset.snapshot === current) return;
    people.dataset.snapshot = current;
    people.replaceChildren(...peers.map(peer => {
      const row = document.createElement('button'), title = document.createElement('strong'), detail = document.createElement('span');
      row.type = 'button';row.className = 'phone-person';row.dataset.peer = peer.public_key;
      title.textContent = peerName(peer);detail.textContent = peerPath(peer);
      row.append(title,detail);row.addEventListener('click',() => show('chat',peer.public_key));return row;
    }));
  }
  function renderMessages(messages) {
    if (!Array.isArray(messages) || messages.length > 200 || !messages.every(m => validKey(m.id) && typeof m.body === 'string' && new TextEncoder().encode(m.body).length <= 4096 && (!m.attachments || Array.isArray(m.attachments) && m.attachments.length <= 4 && m.attachments.every(validFile)) && Number.isSafeInteger(m.created_at) && ['queued','delivered','failed','in_mailbox'].includes(m.status) &&
      (m.from === session.identity.public_key && m.to === selected || m.to === session.identity.public_key && m.from === selected))) throw new Error(copy.errorSession);
    const current = JSON.stringify([messages,fileFacts?.job?.id,fileFacts?.job?.state]);
    element('empty').hidden = messages.length > 0;
    if (current === snapshot) return;
    snapshot = current;
    const atBottom = list.scrollHeight-list.scrollTop-list.clientHeight < 80;
    const focusedFile=document.activeElement?.dataset.fileId, focusedMessage=document.activeElement?.dataset.fileMessage;
    list.replaceChildren(...messages.map(message => {
      const row = document.createElement('article'), text = document.createElement('p'), meta = document.createElement('p');
      const own = message.from === session.identity.public_key;
      row.className = 'phone-message' + (own ? ' own' : '');row.dataset.message = message.id;
      text.className = 'phone-bubble';text.textContent = message.body;text.hidden = message.body === '';meta.className = 'phone-message-meta';
      const date = new Date(message.created_at*1000);
      const time = Number.isFinite(date.getTime()) ? date.toLocaleTimeString('en-GB',{hour:'2-digit',minute:'2-digit'}) : '';
      const retained = message.status === 'in_mailbox' && validKey(message.mailbox) && message.mailbox_expires_at*1000 > Date.now();
      const state = message.status === 'in_mailbox' ? (retained ? 'inMailbox' : 'queued') : message.status;
      meta.textContent = [own ? copy[state] : '',copy['path-'+message.path],time].filter(Boolean).join(' · ');
      row.append(text,meta);return row;
    }));
    for (const message of messages) {
      const row = list.querySelector(`[data-message="${message.id}"]`);
      for (const ref of message.attachments || []) {
        const file = document.createElement('div'), title = document.createElement('p'), button = document.createElement('button');
        file.className = 'phone-message-file'; title.textContent = `${ref.name} · ${ref.size} ${copy.fileBytes}`;
        const ready = fileFacts?.job?.state === 'complete' && fileFacts.job.message === message.id && fileFacts.job.attachment === ref.id;
        button.type = 'button'; button.className = 'phone-file-button'; button.textContent = ready ? copy.fileSave : copy.getFile;
        button.dataset.fileMessage = message.id; button.dataset.fileId = ref.id; button.setAttribute('aria-label', `${button.textContent} ${ref.name}`);
        button.addEventListener('click', () => fileAction(message.id, ref, ready)); file.append(title,button); row.append(file);
      }
    }
    fileControls();
    if(validKey(focusedFile) && validKey(focusedMessage))list.querySelector(`[data-file-id="${focusedFile}"][data-file-message="${focusedMessage}"]`)?.focus({preventScroll:true});
    if (atBottom) list.scrollTop = list.scrollHeight;
  }
  async function refresh() {
    clearTimeout(timer);controller?.abort();const current = ++version;
    if (!session || document.hidden) return;
    renderPeers();element('chat-path').textContent = peerPath(peers.find(peer => peer.public_key === selected));
    controller = new AbortController();const signal = controller.signal;
    try {
      const requestedAt = performance.now();
      const data = await request('people',undefined,signal);
      if (current !== version) return;
      if (!Number.isSafeInteger(data.observed_at) || !Array.isArray(data.people) || data.people.length > 201 || !data.people.every(peer => validKey(peer.public_key) && typeof peer.name === 'string' && typeof peer.on_computer === 'boolean' && typeof peer.host === 'boolean')) throw new Error(copy.errorSession);
      observedAt = data.observed_at+1;observedHere = requestedAt;
      peers = data.people;renderPeers();
      try {
        const facts = await request('files',undefined,signal);
        if (current !== version) return;
        if (!validFileFacts(facts)) throw new Error(copy.fileUnavailable);
        fileFacts = facts;
      } catch(error) {if(current !== version)return;if(error.status===401)throw error;fileFacts=undefined;fileNote=copy.fileUnavailable;}
      fileControls();
      if (!selected && peers.length) selected = peers[0].public_key;
      const peer = peers.find(peer => peer.public_key === selected);
      element('chat-title').textContent = peerName(peer);
      element('chat-path').textContent = peerPath(peer);
      if (view === 'chat' && selected) {
        const data = await request('messages?peer='+encodeURIComponent(selected),undefined,signal);
        if (current !== version) return;
        renderMessages(data.messages);
      }
      status.textContent = '';
    } catch(error) {
      if (current !== version) return;
      if (error.status === 401) clearSession();
      peers = peers.map(peer => ({...peer,path:undefined,expires_at:undefined}));renderPeers();
      if (session) element('chat-path').textContent = peerPath(peers.find(peer => peer.public_key === selected));
      if (error.name !== 'AbortError') status.textContent = error.message;
    } finally {if (current === version && session) timer = setTimeout(refresh,1500);}
  }
  form.addEventListener('submit', async event => {
    event.preventDefault();if (busy) return;
    lock(true);status.textContent = copy.working;
    try {render(await request('join',{token,name:name.value.trim()}));token = '';name.value = '';}
    catch(error) {status.textContent = error.message;}
    finally {lock(false);}
  });
  leave.addEventListener('click', async () => {
    if (busy) return;lock(true);status.textContent = copy.working;
    try {await request('logout',{});clearSession();status.textContent = copy.errorInvite;}
    catch(error) {status.textContent = error.message;}
    finally {lock(false);}
  });
  element('compose').addEventListener('submit',async event => {
    event.preventDefault();if (sending || !session || !selected || !body.value.trim() && !files.length) return;
    const value = body.value, peer = selected, identity = session;
    const selectedFiles = files;
    if (new TextEncoder().encode(value).length > 4096) {element('send-state').textContent = copy.errorMessage;return;}
    sending = true;send.disabled = true;fileControls();element('send-state').textContent = copy.working;
    try {
      const attachments = await uploadFiles(selectedFiles, identity);
      if (fileUpload) {fileUpload.controller.signal.throwIfAborted();fileUpload.phase = 'posting';fileControls();}
      await request('messages',{recipient:peer,body:value,...(attachments.length ? {attachments} : {})});
      if (session === identity && selected === peer) {if (body.value === value) body.value = '';if (files === selectedFiles) {files = [];fileInput.value = '';}element('send-state').textContent = '';refresh();}
    } catch(error) {if (session === identity) element('send-state').textContent = error.name === 'AbortError' ? copy.fileUploadStopped : error.message;}
    finally {if (session === identity) {fileUpload = undefined;sending = false;send.disabled = false;fileControls();}}
  });
  element('home').addEventListener('click',() => show('reachable'));
  element('conversations').addEventListener('click',() => show('chat'));
  element('account').addEventListener('click',() => show('profile'));
  element('back').addEventListener('click',() => show('reachable'));
  document.addEventListener('visibilitychange',refresh);
  const say = (key,...args) => (copy[key] || copy.fileUnavailable).replace(/\{(\d+)\}/g,(match,index) => index < args.length ? String(args[index]) : match);
  const fileBusy = () => fileActing || fileFacts?.busy || fileFacts?.job?.state === 'running';
  function validFile(ref) {return ref && validKey(ref.id) && validKey(ref.blake3) && typeof ref.name === 'string' && Number.isSafeInteger(ref.size) && ref.size >= 0 && ref.size <= 8*1024*1024;}
  function validFileFacts(facts) {const job=facts?.job;return facts && facts.max_file_bytes === 8*1024*1024 && facts.max_files_per_message === 4 && Number.isSafeInteger(facts.pool_bytes) && (!job || /^[a-f0-9]{32}$/.test(job.id) && validKey(job.message) && validKey(job.attachment) && ['running','complete','failed','cancelled'].includes(job.state) && Number.isSafeInteger(job.bytes) && Number.isSafeInteger(job.total) && job.bytes >= 0 && job.bytes <= job.total && job.total <= 8*1024*1024);}
  function fileControls() {
    fileInput.disabled = !session || !fileFacts || sending || fileBusy();
    const picked = element('picked-files'), key = JSON.stringify([files.map(file => [file.name,file.size]),sending]);
    if (picked.dataset.snapshot !== key) {picked.dataset.snapshot = key;picked.replaceChildren(...files.map((file,index) => {
      const item=document.createElement('li'), title=document.createElement('span'), remove=document.createElement('button');title.textContent=`${file.name} · ${file.size} ${copy.fileBytes}`;remove.type='button';remove.className='phone-file-button';remove.textContent=copy.fileRemove;remove.disabled=sending;remove.setAttribute('aria-label',`${copy.fileRemove} ${file.name}`);remove.addEventListener('click',()=>{files=files.filter((_,n)=>n!==index);fileInput.value='';fileControls();});item.append(title,remove);return item;
    }));}
    const uploading=fileUpload?.phase==='upload';element('file-note').textContent=uploading?say('fileUploadCount',fileUpload.index+1,fileUpload.count):fileNote;
    element('upload-progress').hidden=!uploading;element('upload-cancel').hidden=!uploading;
    element('file-usage').textContent=fileFacts?say('fileUsage',fileFacts.pool_bytes,fileFacts.max_pool_bytes):copy.unavailable;
    const job=fileFacts?.job, state=job?job.cancelling&&job.state==='running'?'fileCancelling':({running:'fileReceiving',complete:'fileReady',failed:'fileUnavailable',cancelled:'fileStopped'})[job.state]:'';
    element('file-state').textContent=state?`${copy[state]} ${say('fileProgress',job.bytes,job.total)}`:'';
    element('file-progress').hidden=job?.state!=='running';element('file-progress').max=Math.max(1,job?.total||0);element('file-progress').value=job?.bytes||0;
    element('file-cancel').hidden=job?.state!=='running';element('file-cancel').disabled=!!job?.cancelling||fileActing;
    element('file-clear').disabled=!fileFacts||sending||fileActing||!element('file-clear-confirm').checked;
    list.querySelectorAll('.phone-message-file button').forEach(button=>{button.disabled=!fileFacts||fileBusy()||sending;});
    if (files.length && fileBusy()) send.disabled=true;else send.disabled=sending;
  }
  async function rawFile(path, payload, contentType, signal) {
    const response=await fetch(endpoint(path),{method:'POST',credentials:'same-origin',cache:'no-store',redirect:'error',headers:{'Content-Type':contentType,'X-Beacon-Phone-CSRF':session?.csrf_token||''},body:payload,signal:signal?AbortSignal.any([signal,AbortSignal.timeout(20000)]):AbortSignal.timeout(20000)});
    if(!response.ok){const error=new Error((await response.text()).trim()||copy.fileUnavailable);error.status=response.status;throw error;}return response;
  }
  async function uploadFiles(chosen, identity) {
    if(!chosen.length)return [];
    if(!fileFacts||chosen.length>4||chosen.some(file=>file.size>fileFacts.max_file_bytes))throw new Error(copy.fileInvalid);
    const owned=fileUpload={phase:'upload',index:0,count:chosen.length,controller:new AbortController()}, refs=[];
    for(const [index,file] of chosen.entries()){
      owned.index=index;fileControls();if(session!==identity)throw new Error(copy.errorSession);
      const ref=await(await rawFile('files/upload?name='+encodeURIComponent(file.name),file,'application/octet-stream',owned.controller.signal)).json();
      if(!validFile(ref)||ref.name!==file.name||ref.size!==file.size||refs.some(value=>value.id===ref.id))throw new Error(copy.fileInvalid);refs.push(ref);
    }return refs;
  }
  async function fileAction(message, ref, ready) {
    if(!session||!fileFacts||fileBusy())return;const identity=session;fileActing=true;fileNote='';fileControls();
    const owned=new AbortController();fileDownload=owned;
    try {
      if(ready){const response=await rawFile('files/download',JSON.stringify({message,attachment:ref.id}),'application/json',owned.signal);const blob=await response.blob();if(session!==identity)return;if(blob.size!==ref.size)throw new Error(copy.fileUnavailable);const url=URL.createObjectURL(blob),link=document.createElement('a');link.href=url;link.download=ref.name;document.body.append(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);}
      else {const job=await request('files/fetch',{message,attachment:ref.id});if(session!==identity)return;fileFacts={...fileFacts,job};element('file-storage').open=true;}
    } catch(error){if(session===identity)fileNote=error.message;}
    finally {if(session===identity){fileActing=false;if(fileDownload===owned)fileDownload=undefined;fileControls();refresh();}}
  }
  fileInput.addEventListener('change',()=>{const chosen=Array.from(fileInput.files||[]);if(!selected||!fileFacts||chosen.length>4||chosen.some(file=>file.size>fileFacts.max_file_bytes)){fileNote=copy.fileInvalid;fileInput.value='';}else{files=chosen;fileNote='';}fileControls();});
  element('upload-cancel').addEventListener('click',()=>{if(fileUpload?.phase==='upload')fileUpload.controller.abort();});
  element('file-clear-confirm').addEventListener('change',fileControls);
  element('file-cancel').addEventListener('click',async()=>{if(!session||!fileFacts?.job||fileActing)return;const identity=session;fileActing=true;fileControls();try{await request('files/cancel',{id:fileFacts.job.id});}catch(error){if(session===identity)fileNote=error.message;}finally{if(session===identity){fileActing=false;refresh();}}});
  element('file-clear').addEventListener('click',async()=>{if(!session||sending||fileActing||!element('file-clear-confirm').checked)return;const identity=session;fileActing=true;fileControls();try{await request('files/clear',{confirmed:true});if(session===identity){fileFacts=undefined;fileNote=copy.fileCleared;element('file-clear-confirm').checked=false;}}catch(error){if(session===identity)fileNote=error.message;}finally{if(session===identity){fileActing=false;refresh();}}});
  lock(true);
  request('session').then(render).catch(() => {status.textContent = /^[A-Za-z0-9_-]{43}$/.test(token) ? '' : copy.errorInvite;}).finally(() => lock(false));
})();
