const deliveryCatalogs = new Map(), deliveryLoads = new Map(), deliveryRows = new Map();
let deliveryWords, deliveryWordLanguage = '';
const deliveryText = (key, ...args) => (deliveryWords?.[key] || text('unavailable')).replace(/\{(\d+)\}/g, (match, index) => index < args.length ? String(args[index]) : match);
const deliveryTimestamp = value => Number.isSafeInteger(value) && Number.isFinite(new Date(value * 1000).getTime()) ? timestamp(value) : text('unknown');
function loadDeliveryWords() {
  if (activeArea !== 'messages') return;
  const locale = language;
  if (deliveryCatalogs.has(locale)) { deliveryWords = deliveryCatalogs.get(locale); deliveryWordLanguage = locale; return; }
  if (deliveryLoads.has(locale)) return;
  deliveryLoads.set(locale, fetch(new URL(`i18n/delivery/${locale}.json`, assetBase), { credentials: 'omit', redirect: 'error', signal: AbortSignal.timeout(8000) }).then(async response => {
    if (!response.ok) throw new Error('unavailable'); const table = await response.json();
    if (!table || !Object.values(table).every(value => typeof value === 'string' && value)) throw new Error('unavailable');
    deliveryCatalogs.set(locale, table);
    if (locale === language) { deliveryWords = table; deliveryWordLanguage = locale; renderChatMessages(); }
  }).catch(() => {}).finally(() => deliveryLoads.delete(locale)));
}
function deliveryRow() {
  const row = { article: document.createElement('article'), body: document.createElement('p'), files: document.createElement('ul'), meta: document.createElement('p'), mailbox: document.createElement('p'), paths: document.createElement('details'), summary: document.createElement('summary'), list: document.createElement('ul') };
  row.article.className = 'message-row'; row.body.className = 'message-body'; row.paths.className = 'message-path-details';
  row.summary.style.minHeight = '44px'; row.summary.style.paddingBlock = '10px';
  row.mailbox.className = 'message-mailbox';
  row.files.className = 'message-files'; row.paths.append(row.summary, row.list); row.article.append(row.body, row.files, row.meta, row.mailbox, row.paths); return row;
}
function renderDeliveryEvidence(row, message) {
  const kinds = ['beacon', 'internet', 'beacon-mailbox', 'internet-mailbox', 'computer'];
  const receiptKinds = [...kinds, 'bundle'];
  const states = ['attempting', 'interrupted', 'accepted', 'delivered', 'failed', 'unavailable'];
  const paths = message.paths || [], receipts = message.receipts || [];
  const valid = deliveryWordLanguage === language && Array.isArray(paths) && paths.length <= 4 && Array.isArray(receipts) && receipts.length <= 4 && (paths.length > 0 || receipts.length > 0) && receipts.every(receipt =>
    receiptKinds.includes(receipt.kind) && /^[0-9a-f]{64}$/.test(receipt.id) && Number.isSafeInteger(receipt.received_at) && receipt.received_at > 0) && paths.every(path =>
    kinds.includes(path.kind) && states.includes(path.status) && Number.isSafeInteger(path.offers) && path.offers > 0 && path.outcomes &&
    ['delivered', 'accepted', 'failed', 'unavailable', 'interrupted'].every(key => Number.isSafeInteger(path.outcomes[key]) && path.outcomes[key] >= 0) &&
    Array.isArray(path.recent) && path.recent.length <= 16 && path.recent.every(attempt => states.includes(attempt.status) && Number.isSafeInteger(attempt.offer) && attempt.offer > 0 && Number.isSafeInteger(attempt.started_at) && attempt.started_at > 0));
  row.paths.hidden = !valid; if (!valid) return;
  row.summary.textContent = deliveryText('summary');
  const signature = JSON.stringify([language, message.first_path, paths, receipts]); if (row.evidence === signature) return; row.evidence = signature;
  row.list.replaceChildren(...paths.map(path => {
    const item = document.createElement('li'), title = document.createElement('p'), totals = document.createElement('p'), recent = document.createElement('ol');
    title.textContent = `${deliveryText(path.kind)} · ${path.kind === message.first_path ? deliveryText('first') + ' · ' : ''}${deliveryText(path.status)}`;
    totals.textContent = deliveryText('offers', path.offers) + ' ' + deliveryText('totals', ...['delivered', 'accepted', 'failed', 'unavailable', 'interrupted'].map(key => path.outcomes[key]));
    const heading = document.createElement('p'); heading.textContent = deliveryText('recent');
    recent.replaceChildren(...path.recent.map(attempt => {
      const entry = document.createElement('li'); entry.textContent = deliveryText('attempt', attempt.offer, deliveryText(attempt.status), deliveryTimestamp(Math.floor(attempt.started_at / 1000))); return entry;
    }));
    item.append(title, totals, heading, recent); return item;
  }), ...receipts.map(receipt => {
    const item = document.createElement('li'); item.className = 'message-device-receipt';
    item.textContent = `${deliveryText('receipt', deliveryText(receipt.kind), deliveryTimestamp(Math.floor(receipt.received_at / 1000)))}${receipt.kind === message.first_path ? ' · ' + deliveryText('first') : ''}`;
    return item;
  }));
}
function renderChatMessages() {
	loadSquares();
  loadDeliveryWords();
  renderAttachmentControls();
  peerInput.disabled = false;
  document.querySelector('#conversation-form button').disabled = false;
  const messages = conversations.get(selectedPeer);
  const now = Date.now();
  const liveMailboxes = (messages || []).map(message => message.status === 'in_mailbox' && /^[0-9a-f]{64}$/.test(message.mailbox) && Number.isSafeInteger(message.mailbox_expires_at) && message.mailbox_expires_at * 1000 > now);
  document.querySelector('#conversation-state').textContent = text(!selectedPeer ? 'chooseConversation' : conversationFailed || (!messages ? 'loading' : messages.length ? 'messages' : 'noMessages'));
  document.querySelector('#message-compose').hidden = !messages;
  document.querySelector('#message-send').disabled = sendingMessage;
  const signature = JSON.stringify([ language, selectedPeer, messages, deliveryWordLanguage === language, liveMailboxes ]);
  if (messageList.dataset.snapshot === signature) return;
  messageList.dataset.snapshot = signature;
  const atBottom = messageList.scrollHeight - messageList.scrollTop - messageList.clientHeight < 80;
  const visible = new Set((messages || []).map(message => message.id));
  for (const [id, row] of deliveryRows) if (!visible.has(id)) { row.article.remove(); deliveryRows.delete(id); }
  (messages || []).forEach((message, index) => {
    let row = deliveryRows.get(message.id); if (!row) { row = deliveryRow(); deliveryRows.set(message.id, row); }
    if (messageList.children[index] !== row.article) messageList.insertBefore(row.article, messageList.children[index] || null);
    row.body.textContent = message.body;
    renderMessageFiles(row, message);
    const retained = liveMailboxes[index];
    const status = message.status === 'in_mailbox' ? (retained ? 'in_mailbox' : 'queued') : message.status || 'unknown';
    const family = message.status === 'in_mailbox' && !retained ? '' : deliveryWordLanguage === language && ['beacon', 'internet', 'bundle', 'computer'].includes(message.path) ? deliveryText(message.path) : message.path;
    const label = status === 'in_mailbox' ? deliveryText('inMailbox') : [ 'queued', 'delivered', 'failed' ].includes(status) ? text(status) : status;
    row.meta.textContent = [ `${text('from')}: ${message.from}`, `${text('at')}: ${deliveryTimestamp(message.created_at)}`, label, family ].filter(Boolean).join(' · ');
    row.mailbox.hidden = !retained || deliveryWordLanguage !== language;
    row.mailbox.textContent = row.mailbox.hidden ? '' : deliveryText('mailboxRetention', message.mailbox, deliveryTimestamp(message.mailbox_expires_at));
    renderDeliveryEvidence(row, message);
  });
  if (atBottom) messageList.scrollTop = messageList.scrollHeight;
}

document.querySelector('#conversation-form').addEventListener('submit', event => {
  event.preventDefault();
  chooseConversation(peerInput.value);
  pollDomain();
});

document.querySelector('#message-compose').addEventListener('submit', async event => {
  event.preventDefault();
  const peer = selectedPeer;
  const body = messageBody.value;
  const files = attachmentDrafts.get(peer) || [];
  if (!peer || !body.trim() && !files.length || sendingMessage) return;
  if ((new TextEncoder).encode(body).length > messageBody.maxLength) {
    sendState.textContent = text('uiMessageBodyExceeds4096UTF8Bytes');
    return;
  }
  sendingMessage = true;
  renderMessages();
  sendState.textContent = text('sending');
  try {
    const attachments = await uploadMessageFiles(peer, files);
    if (attachmentUpload) { attachmentUpload.controller.signal.throwIfAborted(); attachmentUpload.phase = 'posting'; renderAttachmentControls(); }
    const response = await postSharing('/_beacon/api/messages', {
      recipient: peer,
      body: body,
      ...(attachments.length ? { attachments } : {})
    });
    const message = await response.json();
    if (!message.id || typeof message.body !== 'string') throw new Error('invalid response');
    const messages = conversations.get(peer) || [];
    conversations.set(peer, [ ...messages.filter(item => item.id !== message.id), message ]);
    if (drafts.get(peer) === body) drafts.delete(peer);
    if (attachmentDrafts.get(peer) === files) attachmentDrafts.delete(peer);
    if (selectedPeer === peer) {
      if (messageBody.value === body) messageBody.value = '';
      document.querySelector('#message-files').value = '';
      conversationFailed = false;
      sendState.textContent = text('messageAccepted');
    }
    pollDomain();
  } catch (error) {
    if (selectedPeer === peer) sendState.textContent = text(error.name === 'AbortError' ? 'fileUploadStopped' : 'sendFailed');
  } finally {
    attachmentUpload = null;
    sendingMessage = false;
    renderMessages();
  }
});

let squaresLoading;
function loadSquares(){
  if(window.beaconSquares){window.beaconSquares.render();return}
  if(activeArea!=='messages' || squaresLoading)return;
  squaresLoading=true;const script=document.createElement('script');script.src=new URL('squares.js',assetBase);
  script.onload=()=>window.beaconSquares?.render();script.onerror=()=>{squaresLoading=false;script.remove()};document.head.append(script);
}
window.beaconChat = { render: renderChatMessages };

const attachmentDrafts = new Map();
const attachmentInput = document.querySelector('#message-files');
let attachmentFacts, attachmentUpload, attachmentTimer, attachmentLoading = false, attachmentActing = false, attachmentPending, attachmentPeer = '', attachmentNote = '';
const attachmentBusy = () => attachmentActing || attachmentFacts?.job?.state === 'running';
function validFileReference(ref) {
  return ref && /^[0-9a-f]{64}$/.test(ref.id) && /^[0-9a-f]{64}$/.test(ref.blake3) && typeof ref.name === 'string' && Number.isSafeInteger(ref.size) && ref.size >= 0 && ref.size <= 8 * 1024 * 1024;
}
function validFileJob(job) {
  return job && /^[0-9a-f]{32}$/.test(job.id) && /^[0-9a-f]{64}$/.test(job.message) && /^[0-9a-f]{64}$/.test(job.attachment) && ['running', 'complete', 'cancelled', 'failed'].includes(job.state) && Number.isSafeInteger(job.bytes) && Number.isSafeInteger(job.total) && job.bytes >= 0 && job.bytes <= job.total && job.total <= 8 * 1024 * 1024;
}
function renderAttachmentControls() {
  if (attachmentPeer !== selectedPeer) { attachmentInput.value = ''; attachmentPeer = selectedPeer; }
  attachmentInput.disabled = sendingMessage || !attachmentFacts;
  const files = attachmentDrafts.get(selectedPeer) || [], picked = document.querySelector('#attachment-picked');
  const signature = JSON.stringify([language, selectedPeer, files.map(file => [file.name, file.size, file.lastModified]), sendingMessage]);
  if (picked.dataset.snapshot !== signature) {
    picked.dataset.snapshot = signature;
    picked.replaceChildren(...files.map((file, index) => {
      const row = document.createElement('li'), name = document.createElement('span'), remove = document.createElement('button');
      name.textContent = `${file.name} · ${file.size} ${text('fileBytes')}`; remove.type = 'button'; remove.className = 'mini-button'; remove.textContent = text('fileRemove'); remove.disabled = sendingMessage;
      remove.setAttribute('aria-label', `${text('fileRemove')} ${file.name}`);
      remove.addEventListener('click', () => { attachmentDrafts.set(selectedPeer, files.filter((_, n) => n !== index)); attachmentInput.value = ''; renderAttachmentControls(); });
      row.append(name, remove); return row;
    }));
  }
  const uploading = attachmentUpload?.phase === 'upload';
  document.querySelector('#attachment-note').textContent = uploading ? text('fileUploadCount', attachmentUpload.index + 1, attachmentUpload.count) : attachmentNote ? text(attachmentNote) : '';
  document.querySelector('#attachment-upload-progress').hidden = !uploading;
  document.querySelector('#attachment-upload-cancel').hidden = !uploading;
  document.querySelector('#attachment-usage').textContent = attachmentFacts ? text('fileUsage', attachmentFacts.pool_bytes, attachmentFacts.max_pool_bytes) : text('unavailable');
  const job = attachmentFacts?.job, progress = document.querySelector('#attachment-job-progress');
  const jobState = job ? job.cancelling && job.state === 'running' ? 'fileCancelling' : ({running:'fileReceiving', complete:'fileReady', cancelled:'fileStopped', failed:'fileUnavailable'})[job.state] : '';
  document.querySelector('#attachment-job-state').textContent = jobState ? `${text(jobState)} ${text('fileProgress', job.bytes, job.total)}` : '';
  progress.hidden = job?.state !== 'running'; progress.max = Math.max(1, job?.total || 0); progress.value = job?.bytes || 0;
  document.querySelector('#attachment-job-cancel').hidden = job?.state !== 'running'; document.querySelector('#attachment-job-cancel').disabled = !!job?.cancelling || attachmentActing;
  document.querySelector('#attachment-clear').disabled = !attachmentFacts || !document.querySelector('#attachment-clear-confirm').checked || sendingMessage || attachmentActing;
  document.querySelectorAll('.message-files button').forEach(button => { button.disabled = attachmentBusy() || sendingMessage; });
  if (!attachmentTimer && !attachmentLoading && activeArea === 'messages' && !document.hidden) refreshAttachmentStatus();
}
async function refreshAttachmentStatus() {
  clearTimeout(attachmentTimer); attachmentTimer = null;
  if (attachmentLoading || document.hidden || activeArea !== 'messages') return;
  attachmentLoading = true;
  try {
    const response = await apiFetch('/_beacon/api/attachments', {cache:'no-store', signal:AbortSignal.timeout(8000)});
    if (!response.ok) throw new Error('unavailable');
    const facts = await response.json();
    if (!Number.isSafeInteger(facts.pool_bytes) || facts.pool_bytes < 0 || facts.max_file_bytes !== 8 * 1024 * 1024 || facts.max_files_per_message !== 4 || facts.job && !validFileJob(facts.job)) throw new Error('invalid response');
    attachmentFacts = facts;
    if (attachmentPending && facts.job && attachmentPending.id === facts.job.id && facts.job.state !== 'running') {
      const pending = attachmentPending; attachmentPending = null;
      if (facts.job.state === 'complete') await downloadMessageFile(pending.message, pending.ref);
    }
  } catch { attachmentFacts = null; }
  finally {
    attachmentLoading = false;
    if (!document.hidden && activeArea === 'messages') attachmentTimer = setTimeout(refreshAttachmentStatus, attachmentFacts?.job?.state === 'running' ? 800 : 3000);
    renderAttachmentControls();
  }
}
async function uploadMessageFiles(peer, files) {
  if (!files.length) return [];
  if (!attachmentFacts || files.length > 4 || files.some(file => file.size > attachmentFacts.max_file_bytes)) throw new Error(text('fileInvalid'));
  const owned = attachmentUpload = {peer, count:files.length, index:0, phase:'upload', controller:new AbortController()}, refs = [];
  for (const [index, file] of files.entries()) {
    owned.index = index; renderAttachmentControls();
    const status = await loadStatus(); owned.controller.signal.throwIfAborted();
    if (!status?.csrf_token) throw new Error(text('fileUnavailable'));
    const response = await apiFetch('/_beacon/api/attachments/upload?name=' + encodeURIComponent(file.name), {method:'POST', headers:{'Content-Type':'application/octet-stream', 'X-Beacon-CSRF':status.csrf_token}, body:file, signal:owned.controller.signal});
    if (!response.ok) throw new Error(text('fileUnavailable'));
    const ref = await response.json();
    if (!validFileReference(ref) || ref.name !== file.name || ref.size !== file.size || refs.some(value => value.id === ref.id)) throw new Error(text('fileInvalid'));
    refs.push(ref);
  }
  return refs;
}
function renderMessageFiles(row, message) {
  const refs = message.attachments || [], signature = JSON.stringify([language, refs]);
  if (row.files.dataset.snapshot === signature) return;
  row.files.dataset.snapshot = signature;
  row.files.replaceChildren(...(Array.isArray(refs) && refs.length <= 4 ? refs.filter(validFileReference) : []).map(ref => {
    const item = document.createElement('li'), name = document.createElement('span'), button = document.createElement('button');
    name.textContent = `${ref.name} · ${ref.size} ${text('fileBytes')}`;
    button.type = 'button'; button.className = 'mini-button'; button.textContent = text('getFile'); button.disabled = attachmentBusy() || sendingMessage;
    button.dataset.fileMessage = message.id; button.dataset.fileAttachment = ref.id; button.setAttribute('aria-label', `${text('getFile')} ${ref.name}`);
    button.addEventListener('click', async () => {
      if (attachmentBusy()) return; attachmentActing = true; attachmentNote = ''; renderAttachmentControls();
      try {
        const job = await (await postSharing('/_beacon/api/attachments/fetch', {message:message.id, attachment:ref.id})).json();
        if (!validFileJob(job)) throw new Error('invalid response');
        attachmentPending = {id:job.id, message:message.id, ref}; attachmentFacts = {...attachmentFacts, job}; document.querySelector('#attachment-storage').open = true;
      } catch { attachmentNote = 'fileUnavailable'; }
      finally { attachmentActing = false; renderAttachmentControls(); refreshAttachmentStatus(); }
    });
    item.append(name, button); return item;
  }));
}
async function downloadMessageFile(message, ref) {
  attachmentActing = true; renderAttachmentControls();
  try {
    const response = await postSharing('/_beacon/api/attachments/download', {message, attachment:ref.id});
    const blob = await response.blob(); if (blob.size !== ref.size) throw new Error('invalid file');
    const url = URL.createObjectURL(blob), anchor = document.createElement('a'); anchor.href = url; anchor.download = ref.name; document.body.append(anchor); anchor.click(); anchor.remove(); setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch { attachmentNote = 'fileUnavailable'; }
  finally { attachmentActing = false; }
}
attachmentInput.addEventListener('change', () => {
  const files = Array.from(attachmentInput.files || []);
  if (!selectedPeer || !attachmentFacts || files.length > 4 || files.some(file => file.size > attachmentFacts.max_file_bytes)) { attachmentNote = 'fileInvalid'; attachmentInput.value = ''; }
  else { attachmentDrafts.set(selectedPeer, files); attachmentNote = ''; }
  renderAttachmentControls();
});
document.querySelector('#attachment-upload-cancel').addEventListener('click', () => { if (attachmentUpload?.phase === 'upload') attachmentUpload.controller.abort(); });
document.querySelector('#attachment-clear-confirm').addEventListener('change', renderAttachmentControls);
document.querySelector('#attachment-clear').addEventListener('click', async () => {
  if (sendingMessage || attachmentActing || !document.querySelector('#attachment-clear-confirm').checked) return;
  attachmentActing = true; renderAttachmentControls();
  try { await postSharing('/_beacon/api/attachments/clear', {confirmed:true}); attachmentPending = null; attachmentNote = 'fileCleared'; document.querySelector('#attachment-clear-confirm').checked = false; }
  catch { attachmentNote = 'fileUnavailable'; }
  finally { attachmentActing = false; refreshAttachmentStatus(); }
});
document.querySelector('#attachment-job-cancel').addEventListener('click', async () => {
  if (!attachmentFacts?.job || attachmentActing) return; attachmentActing = true; renderAttachmentControls();
  try { const job = await (await postSharing('/_beacon/api/attachments/cancel', {id:attachmentFacts.job.id})).json(); if (!validFileJob(job)) throw new Error('invalid response'); attachmentFacts.job = job; attachmentPending = null; }
  catch { attachmentNote = 'fileUnavailable'; }
  finally { attachmentActing = false; refreshAttachmentStatus(); }
});
document.addEventListener('visibilitychange', refreshAttachmentStatus);
