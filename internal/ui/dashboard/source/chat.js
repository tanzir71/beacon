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
  const row = { article: document.createElement('article'), body: document.createElement('p'), meta: document.createElement('p'), mailbox: document.createElement('p'), paths: document.createElement('details'), summary: document.createElement('summary'), list: document.createElement('ul') };
  row.article.className = 'message-row'; row.body.className = 'message-body'; row.paths.className = 'message-path-details';
  row.summary.style.minHeight = '44px'; row.summary.style.paddingBlock = '10px';
  row.mailbox.className = 'message-mailbox';
  row.paths.append(row.summary, row.list); row.article.append(row.body, row.meta, row.mailbox, row.paths); return row;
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
  peerInput.disabled = false;
  document.querySelector('#conversation-form button').disabled = false;
  const messages = conversations.get(selectedPeer);
  document.querySelector('#conversation-state').textContent = text(!selectedPeer ? 'chooseConversation' : conversationFailed || (!messages ? 'loading' : messages.length ? 'messages' : 'noMessages'));
  document.querySelector('#message-compose').hidden = !messages;
  document.querySelector('#message-send').disabled = sendingMessage;
  const signature = JSON.stringify([ language, selectedPeer, messages, deliveryWordLanguage === language ]);
  if (messageList.dataset.snapshot === signature) return;
  messageList.dataset.snapshot = signature;
  const atBottom = messageList.scrollHeight - messageList.scrollTop - messageList.clientHeight < 80;
  const visible = new Set((messages || []).map(message => message.id));
  for (const [id, row] of deliveryRows) if (!visible.has(id)) { row.article.remove(); deliveryRows.delete(id); }
  (messages || []).forEach((message, index) => {
    let row = deliveryRows.get(message.id); if (!row) { row = deliveryRow(); deliveryRows.set(message.id, row); }
    if (messageList.children[index] !== row.article) messageList.insertBefore(row.article, messageList.children[index] || null);
    row.body.textContent = message.body;
    const retained = message.status === 'in_mailbox' && /^[0-9a-f]{64}$/.test(message.mailbox) && Number.isSafeInteger(message.mailbox_expires_at) && message.mailbox_expires_at * 1000 > Date.now();
    const status = message.status === 'in_mailbox' ? (retained ? 'in_mailbox' : 'queued') : message.status || 'unknown';
    const family = deliveryWordLanguage === language && ['beacon', 'internet', 'bundle', 'computer'].includes(message.path) ? deliveryText(message.path) : message.path;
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
  if (!peer || !body.trim() || sendingMessage) return;
  if ((new TextEncoder).encode(body).length > messageBody.maxLength) {
    sendState.textContent = text('uiMessageBodyExceeds4096UTF8Bytes');
    return;
  }
  sendingMessage = true;
  renderMessages();
  sendState.textContent = text('sending');
  try {
    const response = await postSharing('/_beacon/api/messages', {
      recipient: peer,
      body: body
    });
    const message = await response.json();
    if (!message.id || typeof message.body !== 'string') throw new Error('invalid response');
    const messages = conversations.get(peer) || [];
    conversations.set(peer, [ ...messages.filter(item => item.id !== message.id), message ]);
    if (drafts.get(peer) === body) drafts.delete(peer);
    if (selectedPeer === peer) {
      if (messageBody.value === body) messageBody.value = '';
      conversationFailed = false;
      sendState.textContent = text('messageAccepted');
    }
    pollDomain();
  } catch {
    if (selectedPeer === peer) sendState.textContent = text('sendFailed');
  } finally {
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
