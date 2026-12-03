// Private offline files use the existing root job and bounded encrypted I/O.
(() => {
  const endpoint = '/_beacon/api/bundle', catalogs = new Map();
  const style = document.createElement('link'); style.rel = 'stylesheet'; style.href = new URL('bundles.css', assetBase); document.head.append(style);
  const root = document.createElement('section'); root.id = 'network-bundles'; root.className = 'surface'; root.hidden = true;
  root.setAttribute('aria-labelledby', 'bundles-title'); document.querySelector('#area-network').append(root);
  const nodes = {};
  function node(tag, key, parent, className) { const value = document.createElement(tag); nodes[key] = value; if (className) value.className = className; parent.append(value); return value; }
  node('h2', 'title', root).id = 'bundles-title'; node('p', 'intro', root);
  const form = node('form', 'form', root, 'bundle-form'); form.id = 'bundle-export-form'; form.noValidate = true;
  const choices = node('fieldset', 'choices', form); node('legend', 'include', choices);
  for (const key of ['messages', 'addressBook']) {
    const label = node('label', key + 'Label', choices, 'bundle-choice');
    const input = node('input', key, label); input.type = 'checkbox'; input.id = key === 'messages' ? 'bundle-messages' : 'bundle-address-book';
    node('span', key + 'Text', label);
  }
  const label = node('label', 'passphraseLabel', form); label.htmlFor = 'bundle-passphrase';
  const passphrase = node('input', 'passphrase', form); passphrase.id = 'bundle-passphrase'; passphrase.type = 'password'; passphrase.autocomplete = 'new-password'; passphrase.spellcheck = false;
  passphrase.setAttribute('autocapitalize', 'off'); passphrase.setAttribute('aria-describedby', 'bundle-passphrase-help');
  node('p', 'passphraseHelp', form, 'bundle-help').id = 'bundle-passphrase-help';
  const submit = node('button', 'export', form, 'primary-button'); submit.type = 'submit'; submit.id = 'bundle-export';
  node('p', 'deliveryRule', root, 'bundle-help');
  const importForm=node('form','importForm',root,'bundle-form');importForm.id='bundle-import-form';importForm.noValidate=true;
  node('h3','importTitle',importForm);
  const fileLabel=node('label','fileLabel',importForm);fileLabel.htmlFor='bundle-file';
  const file=node('input','file',importForm);file.id='bundle-file';file.type='file';file.accept='.age,application/octet-stream';
  const importLabel=node('label','importPassphraseLabel',importForm);importLabel.htmlFor='bundle-import-passphrase';
  const importPhrase=node('input','importPassphrase',importForm);importPhrase.id='bundle-import-passphrase';importPhrase.type='password';importPhrase.autocomplete='off';importPhrase.spellcheck=false;importPhrase.setAttribute('autocapitalize','off');importPhrase.setAttribute('aria-describedby','bundle-upload-help');
  node('p','uploadHelp',importForm,'bundle-help').id='bundle-upload-help';
  const importButton=node('button','import',importForm,'primary-button');importButton.type='submit';importButton.id='bundle-import';
  const state = node('p', 'state', root); state.id = 'bundle-state'; state.setAttribute('role', 'status');
  node('p', 'detail', root).id = 'bundle-detail';
  const actions = node('div', 'actions', root, 'bundle-actions');
  const cancel = node('button', 'cancel', actions, 'mini-button'); cancel.type = 'button'; cancel.id = 'bundle-cancel';
  const download = node('button', 'download', actions, 'primary-button'); download.type = 'button'; download.id = 'bundle-download';
  let words, facts, job, timer, reader, generation = 0, acting = false, downloading = false, uploading = false, uploadController, uploadTotal=0, note = '', detail = '', progress = 0, downloadTotal = 0, context = '', detailLanguage = language;
  const operator = () => { try { return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || ''); } catch { return false; } };
  const say = (key, ...args) => (words?.[key] || key).replace(/\{(\d+)\}/g, (_, index) => index < args.length ? String(args[index]) : _);
  const set = (element, value) => { if (element.textContent !== String(value)) element.textContent = String(value); };
  const integer = value => Number.isSafeInteger(value) && value >= 0;
  const number = value => new Intl.NumberFormat(language === 'bn' ? 'bn-Latn' : 'en', { numberingSystem: 'latn' }).format(value);
  const running = () => job && ['running', 'canceling'].includes(job.state);
  function validFacts(value) {
    return value && ['available', 'messages', 'address_book', 'has_job'].every(key => typeof value[key] === 'boolean') &&
      ['max_archive_bytes', 'max_chunk_bytes', 'max_upload_chunk_bytes', 'min_passphrase_runes', 'max_passphrase_bytes'].every(key => integer(value[key]) && value[key] > 0) && value.max_upload_chunk_bytes <= 24*1024 &&
      value.max_chunk_bytes <= value.max_archive_bytes && value.min_passphrase_runes <= value.max_passphrase_bytes;
  }
  function validJob(value) {
    return value && /^[a-f0-9]{32}$/.test(value.id) && ['export', 'import','shelf-pack','shelf-import','shelf-clear'].includes(value.operation) && ['running', 'canceling', 'completed', 'failed', 'canceled'].includes(value.state) &&
      value.result && integer(value.result.bytes) && (value.operation.startsWith('shelf-') ? integer(facts.max_shelf_archive_bytes) && facts.max_shelf_archive_bytes<=513*1024*1024 && value.result.bytes<=facts.max_shelf_archive_bytes : value.result.bytes<=facts.max_archive_bytes) && (value.result.saved === undefined || typeof value.result.saved === 'boolean') &&
      !(value.state === 'completed' && value.operation === 'export' && value.result.bytes === 0);
  }
  function render() {
    if (!words) return;
    root.hidden = false;
    for (const key of ['title', 'intro', 'include', 'passphraseLabel', 'export', 'deliveryRule', 'cancel', 'download','importTitle','fileLabel','uploadHelp','import']) set(nodes[key], say(key));
    set(importLabel,say('passphraseLabel'));
    set(nodes.messagesText, say('messages')); set(nodes.addressBookText, say('addressBook'));
    set(nodes.passphraseHelp, say('passphraseHelp', facts?.min_passphrase_runes || '12'));
    const available = operator() && facts?.available && (facts.messages || facts.address_book), busy = acting || downloading || uploading || running();
    form.hidden = !available;
    importForm.hidden=!available;file.disabled=importPhrase.disabled=importButton.disabled=!!busy;
    choices.disabled = !!busy; passphrase.disabled = !!busy; submit.disabled = !available || !!busy;
    nodes.messages.disabled = !!busy || !facts?.messages; nodes.addressBook.disabled = !!busy || !facts?.address_book;
    if (!facts?.messages) nodes.messages.checked = false; if (!facts?.address_book) nodes.addressBook.checked = false;
    cancel.hidden = !operator() || !running(); cancel.disabled = acting || job?.state === 'canceling';
    download.hidden = !operator() || job?.operation !== 'export' || job?.state !== 'completed' || !!job?.result.saved;
    download.disabled = acting || downloading;
    root.setAttribute('aria-busy', String(!!busy));
    let message = !operator() ? say('operatorOnly') : !available ? say('unavailable') : say('choose');
    if (available && job) {
      if (job.state === 'running') message = job.phase==='uploading' && integer(job.result.uploaded_bytes) && integer(job.result.upload_bytes)?say('uploading',number(job.result.uploaded_bytes),number(job.result.upload_bytes)):say(['preparing', 'encrypting'].includes(job.phase) ? job.phase : 'working');
      else if (job.state === 'completed') message = job.operation.startsWith('shelf-') ? say(job.operation==='shelf-clear'?'shelfCleared':job.operation==='shelf-pack'?'shelfPacked':'shelfImported') : say(job.operation === 'import' ? 'imported' : job.result.saved ? 'savedElsewhere' : 'ready', number(job.result.bytes));
      else message = say(job.state);
      if (job.operation === 'import' && integer(job.result.events?.processed) && integer(job.result.contacts?.contacts)) message += ' ' + say('applied', number(job.result.events.processed), number(job.result.contacts.contacts));
      if (job.state === 'completed' && job.operation === 'export' && job.result.attachment_files > 0) message += ' ' + say('filesIncluded', number(job.result.attachment_files));
      if (job.operation === 'import' && job.result.attachments?.files > 0) message += ' ' + say('filesApplied', number(job.result.attachments.files));
      if (job.state === 'completed' && job.result.missing_attachments > 0) message += ' ' + say('filesMissing', number(job.result.missing_attachments));
    }
    if (note) message = say(note, number(progress), number(uploading?uploadTotal:downloading ? downloadTotal : job?.result.bytes || 0));
    set(state, message); set(nodes.detail, detail || (job?.state === 'failed' ? job.error || '' : ''));
  }
  async function responseJSON(response) {
    if (!response.ok) { const message = await response.text(); throw new Error(message.length <= 4096 ? message : say('unavailable')); }
    return response.json();
  }
  async function post(action, payload, signal) {
    const deadline=()=>signal?AbortSignal.any([signal,AbortSignal.timeout(5000)]):AbortSignal.timeout(5000);
    const status = await responseJSON(await apiFetch('/_beacon/api/status', { cache: 'no-store', signal: deadline() }));
    if (typeof status.csrf_token !== 'string' || !status.csrf_token) throw new Error(say('unavailable'));
    const response = await apiFetch(endpoint + '/' + action, { method: 'POST', cache: 'no-store', signal: deadline(), headers: { 'Content-Type': 'application/json', 'X-Beacon-CSRF': status.csrf_token }, body: JSON.stringify(payload) });
    const accepted = await responseJSON(response);
    if (response.status !== 202 || !/^[a-f0-9]{32}$/.test(accepted.id) || action === 'cancel' && accepted.id !== payload.id) throw new Error(say('unavailable'));
    if(action==='upload/chunk'){if(accepted.id!==payload.id || !integer(accepted.offset))throw new Error(say('unavailable'));return accepted.offset}
    return accepted.id;
  }
  async function refresh() {
    clearTimeout(timer); reader?.abort(); const current = ++generation;
    if (document.hidden || activeArea !== 'network') { passphrase.value = ''; importPhrase.value=''; return; }
    const owned = new AbortController(); reader = owned; const locale = language;
    const timeout = setTimeout(() => owned.abort(), 5000);
    try {
      if (!catalogs.has(locale)) {
        const value = await responseJSON(await fetch(new URL(`i18n/bundles/${locale}.json`, assetBase), { signal: owned.signal, credentials: 'omit', redirect: 'error' }));
        if (!value || !Object.values(value).every(item => typeof item === 'string' && item) || !value.title) throw new Error('unavailable');
        catalogs.set(locale, value);
      }
      if (current !== generation) return; words = catalogs.get(locale);
      if (!operator()) { facts = null; job = null; note = ''; detail = ''; passphrase.value = ''; importPhrase.value='';file.value=''; return; }
      const value = await responseJSON(await apiFetch(endpoint, { cache: 'no-store', signal: owned.signal }));
      if (!validFacts(value)) throw new Error(say('unavailable'));
      if (current !== generation) return; facts = value;
      let latest = null;
      if (facts.available && facts.has_job) {
        latest = await responseJSON(await apiFetch(endpoint + '/jobs/current', { cache: 'no-store', signal: owned.signal }));
        if (!validJob(latest)) throw new Error(say('unavailable'));
      }
      if (current !== generation) return;
      if (!acting && !downloading && !uploading && (job?.id !== latest?.id || job?.state !== latest?.state)) { note = ''; detail = ''; }
      job = latest;
    } catch {
      if (current === generation) { facts = null; job = null; }
    } finally {
      clearTimeout(timeout);
      if (current === generation) { render(); if (!document.hidden && activeArea === 'network') timer = setTimeout(refresh, 2000); }
    }
  }
  form.addEventListener('submit', async event => {
    event.preventDefault(); if (acting || downloading || running() || !facts?.available || !operator()) return;
    note = ''; detail = '';
    if (!nodes.messages.checked && !nodes.addressBook.checked) { note = 'selection'; render(); nodes.messages.focus(); return; }
    const phrase = passphrase.value, bytes = new TextEncoder().encode(phrase);
    if (Array.from(phrase).length < facts.min_passphrase_runes || bytes.length > facts.max_passphrase_bytes || /^\p{White_Space}*$/u.test(phrase) || new TextDecoder('utf-8', { fatal: true }).decode(bytes) !== phrase) { note = 'invalidPassphrase'; render(); passphrase.focus(); return; }
    const locale = language; acting = true; render();
    try { await post('export', { messages: nodes.messages.checked, address_book: nodes.addressBook.checked, passphrase: phrase }); }
    catch (error) { note = 'failed'; detail = locale === language ? error.message : ''; }
    finally { passphrase.value = ''; acting = false; render(); refresh(); }
  });
  passphrase.addEventListener('paste', event => {
    if (/[\r\n]/.test(event.clipboardData?.getData('text') || '')) { event.preventDefault(); note = 'singleLine'; detail = ''; render(); }
  });
  passphrase.addEventListener('input', () => { note = ''; detail = ''; render(); });
  importForm.addEventListener('submit',async event=>{
    event.preventDefault();if(acting || uploading || downloading || running() || !facts?.available || !operator())return;
    note='';detail='';const selectedFile=file.files[0], phrase=importPhrase.value, bytes=new TextEncoder().encode(phrase);
    if(!selectedFile || selectedFile.size<1 || selectedFile.size>facts.max_archive_bytes){note='invalidFile';render();file.focus();return}
    if(Array.from(phrase).length<facts.min_passphrase_runes || bytes.length>facts.max_passphrase_bytes || /^\p{White_Space}*$/u.test(phrase) || new TextDecoder('utf-8',{fatal:true}).decode(bytes)!==phrase){note='invalidPassphrase';render();importPhrase.focus();return}
    let id;const locale=language, chunkSize=facts.max_upload_chunk_bytes;uploadController=new AbortController();uploadTotal=selectedFile.size;progress=0;uploading=true;acting=true;render();
    try{
      id=await post('upload',{size:selectedFile.size,passphrase:phrase},uploadController.signal);
      importPhrase.value='';file.value='';acting=false;job={id,operation:'import',state:'running',phase:'uploading',result:{bytes:0,uploaded_bytes:0,upload_bytes:uploadTotal}};note='uploading';render();
      while(progress<uploadTotal){
        const data=new Uint8Array(await selectedFile.slice(progress,Math.min(progress+chunkSize,uploadTotal)).arrayBuffer());
        const next=await post('upload/chunk',{id,offset:progress,data:btoa(String.fromCharCode(...data))},uploadController.signal);
        if(next!==progress+data.length)throw new Error(say('unavailable'));progress=next;render();
      }
      note='';
    }catch(error){note=uploadController.signal.aborted?'canceling':'failed';detail=locale===language && error.name!=='AbortError'?error.message:'';if(id)try{await post('cancel',{id})}catch{}}
    finally{importPhrase.value='';file.value='';uploading=false;acting=false;uploadController=undefined;render();refresh()}
  });
  importPhrase.addEventListener('paste',event=>{if(/[\r\n]/.test(event.clipboardData?.getData('text') || '')){event.preventDefault();note='singleLine';detail='';render()}});
  importPhrase.addEventListener('input',()=>{note='';detail='';render()});
  cancel.addEventListener('click', async () => {
    if (acting || !running() || job.state === 'canceling' || !operator()) return;
    const locale = language; acting = true; note = ''; detail = ''; render();
    uploadController?.abort();
    try { await post('cancel', { id: job.id }); }
    catch (error) { note = 'failed'; detail = locale === language ? error.message : ''; }
    finally { acting = false; render(); refresh(); }
  });
  download.addEventListener('click', async () => {
    if (downloading || acting || !facts?.available || job?.state !== 'completed' || job.operation !== 'export' || job.result.saved || !operator()) return;
    const id = job.id, total = job.result.bytes, chunkSize = facts.max_chunk_bytes, chunks = [], locale = language;
    downloading = true; downloadTotal = total; note = 'downloading'; detail = ''; progress = 0; render();
    try {
      while (progress < total) {
        const size = Math.min(chunkSize, total - progress);
        const chunk = await responseJSON(await apiFetch(`${endpoint}/jobs/${id}/chunk?offset=${progress}&size=${size}`, { cache: 'no-store', signal: AbortSignal.timeout(5000) }));
        if (chunk.total !== total || typeof chunk.data !== 'string' || chunk.data.length !== 4 * Math.ceil(size / 3)) throw new Error(say('unavailable'));
        const binary = atob(chunk.data); if (binary.length !== size) throw new Error(say('unavailable'));
        chunks.push(Uint8Array.from(binary, character => character.charCodeAt(0))); progress += size; render();
      }
      const url = URL.createObjectURL(new Blob(chunks, { type: 'application/octet-stream' }));
      const link = document.createElement('a'); link.href = url; link.download = 'beacon-bundle.age'; document.body.append(link); link.click(); link.remove(); setTimeout(() => URL.revokeObjectURL(url), 1000);
      note = job?.id === id ? 'downloadStarted' : '';
    } catch (error) { note = 'failed'; detail = locale === language ? error.message : ''; }
    finally { downloading = false; render(); }
  });
  const update = () => { const next = `${activeArea}:${language}:${document.hidden}:${operator()}`; if (next !== context) { if (detailLanguage !== language) { detail = ''; detailLanguage = language; } context = next; refresh(); } };
  document.addEventListener('visibilitychange', update);
  window.beaconBundles = { refresh: update };
})();
