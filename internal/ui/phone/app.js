(() => {
  const copy = JSON.parse(document.querySelector('#phone-copy').content.textContent);
  const element = id => document.getElementById('phone-' + id);
  const form = element('join'), joined = element('joined'), name = element('name'), start = element('start');
  const leave = element('leave'), status = element('status'), body = element('body'), send = element('send');
  const list = element('message-list'), people = element('people');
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
    if (peer !== undefined && peer !== selected) {selected = peer;body.value = '';snapshot = '';element('send-state').textContent = '';list.replaceChildren();}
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
    if (!Array.isArray(messages) || messages.length > 200 || !messages.every(m => validKey(m.id) && typeof m.body === 'string' && new TextEncoder().encode(m.body).length <= 4096 && Number.isSafeInteger(m.created_at) && ['queued','delivered','failed','in_mailbox'].includes(m.status) &&
      (m.from === session.identity.public_key && m.to === selected || m.to === session.identity.public_key && m.from === selected))) throw new Error(copy.errorSession);
    const current = JSON.stringify(messages);
    element('empty').hidden = messages.length > 0;
    if (current === snapshot) return;
    snapshot = current;
    const atBottom = list.scrollHeight-list.scrollTop-list.clientHeight < 80;
    list.replaceChildren(...messages.map(message => {
      const row = document.createElement('article'), text = document.createElement('p'), meta = document.createElement('p');
      const own = message.from === session.identity.public_key;
      row.className = 'phone-message' + (own ? ' own' : '');row.dataset.message = message.id;
      text.className = 'phone-bubble';text.textContent = message.body;
      const date = new Date(message.created_at*1000);
      const time = Number.isFinite(date.getTime()) ? date.toLocaleTimeString('en-GB',{hour:'2-digit',minute:'2-digit'}) : '';
      const retained = message.status === 'in_mailbox' && validKey(message.mailbox) && message.mailbox_expires_at*1000 > Date.now();
      const state = message.status === 'in_mailbox' ? (retained ? 'inMailbox' : 'queued') : message.status;
      meta.textContent = [own ? copy[state] : '',copy['path-'+message.path],time].filter(Boolean).join(' · ');
      row.append(text,meta);return row;
    }));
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
    event.preventDefault();if (sending || !session || !selected || !body.value.trim()) return;
    const value = body.value, peer = selected, identity = session;
    if (new TextEncoder().encode(value).length > 4096) {element('send-state').textContent = copy.errorMessage;return;}
    sending = true;send.disabled = true;element('send-state').textContent = copy.working;
    try {
      await request('messages',{recipient:peer,body:value});
      if (session === identity && selected === peer) {if (body.value === value) body.value = '';element('send-state').textContent = '';refresh();}
    } catch(error) {if (session === identity) element('send-state').textContent = error.message;}
    finally {sending = false;send.disabled = false;}
  });
  element('home').addEventListener('click',() => show('reachable'));
  element('conversations').addEventListener('click',() => show('chat'));
  element('account').addEventListener('click',() => show('profile'));
  element('back').addEventListener('click',() => show('reachable'));
  document.addEventListener('visibilitychange',refresh);
  lock(true);
  request('session').then(render).catch(() => {status.textContent = /^[A-Za-z0-9_-]{43}$/.test(token) ? '' : copy.errorInvite;}).finally(() => lock(false));
})();
