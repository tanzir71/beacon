// Private contact and invite controls load only after entering People.
(() => {
  const style = document.createElement('link');
  style.rel = 'stylesheet';
  style.href = new URL('contacts.css', assetBase);
  document.head.append(style);
  const section = document.createElement('section');
  section.id = 'contacts-card';
  section.className = 'contacts-card';
  section.hidden = true;
  section.setAttribute('aria-labelledby', 'contacts-title');
  document.querySelector('#people-list').before(section);
  const elements = {};
  function add(tag, key, parent = section) {
    const item = document.createElement(tag);
    if (key) elements[key] = item;
    parent.append(item);
    return item;
  }
  add('h2', 'title').id = 'contacts-title';
  add('p', 'explanation');
  const state = add('p', 'state');
  state.id = 'contacts-state';
  state.setAttribute('role', 'status');
  const create = add('button', 'create');
  create.id = 'contact-invite-create';
  create.className = 'mini-button';
  const createSMS = add('button', 'createSMS');
  createSMS.id = 'contact-sms-create';
  createSMS.className = 'mini-button';
  const createPhone = add('button', 'createPhone');
  createPhone.id = 'phone-invite-create';
  createPhone.className = 'mini-button';
  add('p', 'phoneHelp');
  const invitation = add('section', 'invitation');
  invitation.hidden = true;
  add('h3', 'inviteTitle', invitation).id = 'contact-invite-title';
  const qr = add('img', 'qr', invitation);
  qr.id = 'contact-invite-qr';
  qr.width = qr.height = 640;
  const inviteText = add('textarea', 'inviteText', invitation);
  inviteText.id = 'contact-invite-text';
  inviteText.readOnly = true;
  inviteText.rows = 3;
  inviteText.setAttribute('aria-labelledby', 'contact-invite-title');
  const copy = add('button', 'copy', invitation);
  copy.className = 'mini-button';
  add('p', 'expiry', invitation);
  add('p', 'smsLength', invitation).id = 'contact-sms-length';
  const form = add('form', 'form');
  form.id = 'contact-accept-form';
  const inviteLabel = add('label', 'inviteLabel', form);
  inviteLabel.htmlFor = 'contact-accept-text';
  const input = add('textarea', 'input', form);
  input.id = 'contact-accept-text';
  input.maxLength = 2200;
  input.rows = 3;
  input.required = true;
  input.spellcheck = false;
  input.autocomplete = 'off';
  const nameLabel = add('label', 'nameLabel', form);
  nameLabel.htmlFor = 'contact-name';
  const name = add('input', 'name', form);
  name.id = 'contact-name';
  name.maxLength = 80;
  name.autocomplete = 'off';
  add('p', 'nameHelp', form).id = 'contact-name-help';
  name.setAttribute('aria-describedby', 'contact-name-help');
  add('p', 'sessionPermission', form).id = 'contact-session-permission';
  const accept = add('button', 'accept', form);
  accept.type = 'submit';
  accept.className = 'primary-button';
  accept.setAttribute('aria-describedby', 'contact-session-permission');
  const spoken = add('section', 'spoken');
  spoken.setAttribute('aria-labelledby', 'contact-spoken-title');
  add('h3', 'spokenTitle', spoken).id = 'contact-spoken-title';
  add('p', 'spokenHelp', spoken).id = 'contact-spoken-help';
  const spokenForm = add('form', 'spokenForm', spoken);
  spokenForm.id = 'contact-spoken-form';
  spokenForm.setAttribute('aria-describedby', 'contact-spoken-help');
  const lighthouseLabel = add('label', 'spokenLighthouse', spokenForm);
  lighthouseLabel.htmlFor = 'contact-spoken-lighthouse';
  const lighthouse = add('select', 'lighthouse', spokenForm);
  lighthouse.id = 'contact-spoken-lighthouse';
  const chooseLighthouse = document.createElement('option');
  chooseLighthouse.value = '';
  lighthouse.append(chooseLighthouse);
  const loadLighthouses = add('button', 'spokenLoad', spokenForm);
  loadLighthouses.id = 'contact-spoken-load';
  loadLighthouses.type = 'button';
  loadLighthouses.className = 'mini-button';
  const offerSpoken = add('button', 'spokenOffer', spokenForm);
  offerSpoken.id = 'contact-spoken-offer';
  offerSpoken.type = 'button';
  offerSpoken.className = 'mini-button';
  const cancelSpoken = add('button', 'spokenCancel', spokenForm);
  cancelSpoken.id = 'contact-spoken-cancel';
  cancelSpoken.type = 'button';
  cancelSpoken.className = 'mini-button';
  const spokenLabel = add('label', 'spokenWords', spokenForm);
  spokenLabel.htmlFor = 'contact-spoken-words';
  const spokenInput = add('input', 'spokenInput', spokenForm);
  spokenInput.id = 'contact-spoken-words';
  spokenInput.maxLength = 80;
  spokenInput.required = true;
  spokenInput.spellcheck = false;
  spokenInput.autocomplete = 'off';
  spokenInput.setAttribute('autocapitalize', 'none');
  const spokenNameLabel = add('label', 'spokenName', spokenForm);
  spokenNameLabel.htmlFor = 'contact-spoken-name';
  const spokenName = add('input', 'spokenNameInput', spokenForm);
  spokenName.id = 'contact-spoken-name';
  spokenName.maxLength = 80;
  spokenName.autocomplete = 'off';
  const joinSpoken = add('button', 'spokenJoin', spokenForm);
  joinSpoken.id = 'contact-spoken-join';
  joinSpoken.type = 'submit';
  joinSpoken.className = 'primary-button';
  joinSpoken.setAttribute('aria-describedby', 'contact-session-permission contact-spoken-help');
  const list = add('div', 'list');
  list.id = 'contacts-list';
  list.className = 'people-list';
  const rows = new Map(), catalogs = new Map();
  const phoneSection = add('section');
  phoneSection.id = 'joined-phones';
  const phoneTitle = add('h3', null, phoneSection), phoneList = add('div', null, phoneSection);
  phoneList.className = 'people-list';
  const phoneRows = new Map();
  let phones = [], phoneFiles = new Map();
  const discoveredTitle = document.createElement('h2');
  document.querySelector('#people-list').before(discoveredTitle);
  let words, contacts = [], failed = false, busy = false, timer, controller, version = 0, observed = 0, result = '', resultError = '', resultLanguage = '', generated, spokenExpires = 0;
  const cText = (key, ...args) => (words?.[key] || key).replace(/\{(\d+)\}/g, (match, index) => index < args.length ? String(args[index]) : match);
  function operator() {
    try { return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || ''); } catch { return false; }
  }
  function buildRow(contact) {
    const row = document.createElement('article');
    row.className = 'person-row';
    row.dataset.contact = contact.public_key;
    const heading = document.createElement('h3');
    const key = document.createElement('code');
    key.textContent = contact.public_key;
    const trust = document.createElement('p');
    trust.tabIndex = -1;
    trust.className = 'contact-trust';
    const path = document.createElement('p');
    const message = document.createElement('button');
    message.type = 'button';
    message.className = 'mini-button';
    message.dataset.action = 'message-saved-contact';
    message.addEventListener('click', () => { chooseConversation(contact.public_key); location.hash = 'messages'; });
    const details = document.createElement('details');
    const summary = document.createElement('summary');
    const help = document.createElement('p');
    const number = document.createElement('code');
    number.className = 'contact-number';
    const compare = document.createElement('form');
    const label = document.createElement('label');
    const comparison = document.createElement('input');
    comparison.id = 'contact-number-' + contact.public_key;
    comparison.name = 'safety_number';
    comparison.autocomplete = 'off';
    comparison.inputMode = 'numeric';
    comparison.maxLength = 90;
    comparison.required = true;
    label.htmlFor = comparison.id;
    const confirm = document.createElement('button');
    confirm.className = 'mini-button';
    confirm.type = 'submit';
    compare.append(label, comparison, confirm);
    details.append(summary, help, number, compare);
    row.append(heading, key, trust, path, message, details);
    list.append(row);
    compare.addEventListener('submit', event => {
      event.preventDefault();
      act(async () => {
        await mutate('/_beacon/api/contacts/verify', { public_key: contact.public_key, safety_number: comparison.value, confirmed: true });
        result = 'verifiedSaved';
      });
    });
    return { row, heading, trust, path, message, summary, help, number, compare, label, comparison, confirm };
  }
  function render() {
    if (!words) return;
    section.hidden = false;
    phoneSection.hidden = !operator() || !phones.length;
    phoneTitle.textContent = cText('joinedPhones');
    const presentPhones = new Set();
    for (const phone of phones) {
      presentPhones.add(phone.public_key);
      let row = phoneRows.get(phone.public_key);
      if (!row) {
        const article = document.createElement('article'), heading = document.createElement('h3'), detail = document.createElement('p'), message = document.createElement('button'), storage = document.createElement('p'), help = document.createElement('p'), label = document.createElement('label'), confirm = document.createElement('input'), confirmation = document.createTextNode(''), clear = document.createElement('button');
        article.className = 'person-row';article.dataset.phone = phone.public_key;message.type = 'button';message.className = 'mini-button';
        message.addEventListener('click',() => {chooseConversation(phone.public_key);location.hash = 'messages';});
        label.className = 'phone-file-confirm';confirm.type = 'checkbox';confirm.id = 'phone-files-confirm-' + phone.public_key;label.htmlFor = confirm.id;label.append(confirm,confirmation);
        help.id = 'phone-files-help-' + phone.public_key;clear.type = 'button';clear.className = 'mini-button';clear.setAttribute('aria-describedby',help.id);clear.dataset.clearPhone = phone.public_key;
        confirm.addEventListener('change',render);
        clear.addEventListener('click',() => { if (!confirm.checked) return; act(async () => { await mutate('/_beacon/api/attachments/clear-hosted',{public_key:phone.public_key,confirmed:true});confirm.checked = false;result = 'phoneFilesCleared'; }); });
        article.append(heading,detail,message,storage,help,label,clear);phoneList.append(article);row = {article,heading,detail,message,storage,help,label,confirm,confirmation,clear};phoneRows.set(phone.public_key,row);
      }
      row.heading.textContent = phone.name;row.detail.textContent = cText('heldPhone');row.message.textContent = text('messageContact');
      const files = phoneFiles.get(phone.public_key), canClear = operator() && !busy && !!files && files.files > 0;
      row.storage.textContent = files ? cText('phoneFileStorage',files.files,Math.ceil(files.bytes/1024),files.active_sessions) : cText('phoneFileUnavailable');
      row.help.textContent = cText(files && files.files === 0 && files.bytes === 0 ? 'phoneFileEmpty' : files?.active_sessions === 0 ? 'phoneFileNoSessions' : 'phoneFileClearHelp');
      row.confirmation.textContent = cText('phoneFileClearConfirm',phone.name);row.clear.textContent = cText('phoneFileClear');row.confirm.disabled = !canClear;row.clear.disabled = !canClear || !row.confirm.checked;
    }
    for (const [key,row] of phoneRows) if (!presentPhones.has(key)) {row.article.remove();phoneRows.delete(key);}
    discoveredTitle.textContent = cText('discoveredTitle');
    for (const key of ['title', 'explanation', 'create', 'createSMS', 'createPhone', 'phoneHelp', 'inviteLabel', 'nameLabel', 'nameHelp', 'sessionPermission', 'accept', 'spokenTitle', 'spokenHelp', 'spokenLighthouse', 'spokenLoad', 'spokenOffer', 'spokenCancel', 'spokenWords', 'spokenName', 'spokenJoin']) elements[key].textContent = cText(key);
    if (generated?.format === 'phone' && generated.expires_at <= Date.now()/1000) {generated = undefined;inviteText.value = '';qr.removeAttribute('src');invitation.hidden = true;result = 'phoneExpired';}
    if (spokenExpires && spokenExpires <= Date.now()/1000) {
      spokenExpires = 0;
      if (generated?.format === 'spoken') { generated = undefined; inviteText.value = ''; invitation.hidden = true; result = 'spokenExpired'; }
    }
    elements.inviteTitle.textContent = cText(generated?.format === 'sms' ? 'smsTitle' : generated?.format === 'spoken' ? 'spokenTitle' : generated?.format === 'phone' ? 'phoneTitle' : 'inviteTitle');
    copy.textContent = cText(generated?.format === 'sms' ? 'copySMS' : generated?.format === 'spoken' ? 'spokenCopy' : generated?.format === 'phone' ? 'phoneCopy' : 'copy');
    chooseLighthouse.textContent = cText(lighthouse.options.length > 1 ? 'spokenChoose' : 'spokenNone');
    qr.alt = cText(generated?.format === 'phone' ? 'phoneQRAlt' : 'qrAlt');
    const canChange = operator() && !busy;
    create.disabled = createSMS.disabled = createPhone.disabled = accept.disabled = input.disabled = name.disabled = !canChange;
    lighthouse.disabled = loadLighthouses.disabled = spokenInput.disabled = spokenName.disabled = !canChange;
    offerSpoken.disabled = !canChange || !lighthouse.value || spokenExpires > 0;
    joinSpoken.disabled = !canChange || !lighthouse.value;
    cancelSpoken.disabled = !canChange || !spokenExpires;
    copy.disabled = !generated || busy;
    state.textContent = !operator() ? cText('operatorOnly') : busy ? cText('working') : resultError && resultLanguage === language ? resultError : result ? cText(result) : failed ? cText('unavailable') : cText(contacts.length ? 'loaded' : 'empty');
    elements.expiry.textContent = generated ? cText('expires', timestamp(generated.expires_at)) : '';
    elements.smsLength.hidden = generated?.format !== 'sms';
    elements.smsLength.textContent = generated?.format === 'sms' ? cText('smsLength', generated.characters) : '';
    const present = new Set();
    for (const contact of contacts) {
      present.add(contact.public_key);
      let item = rows.get(contact.public_key);
      if (!item) { item = buildRow(contact); rows.set(contact.public_key, item); }
      item.heading.textContent = contact.name || cText('unnamed');
      item.trust.textContent = contact.verified ? '✓ ' + cText('verified') : '○ ' + cText('unverified');
      const current = !failed && performance.now() - observed < 60000;
      item.path.textContent = current && contact.reachable ? '● ' + text('reachable') : current ? cText(contact.record_expired ? 'recordExpired' : 'noPath') : text('unknown');
      item.summary.textContent = cText('compare');
      item.help.textContent = cText('compareFirst');
      item.number.textContent = contact.safety_number;
      item.label.textContent = cText('otherNumber');
      item.message.textContent = text('messageContact');
      item.confirm.textContent = cText('confirm');
      if (contact.verified && item.compare.contains(document.activeElement)) item.trust.focus({preventScroll:true});
      item.compare.hidden = contact.verified;
      item.comparison.disabled = item.confirm.disabled = !canChange;
    }
    for (const [key, item] of rows) if (!present.has(key)) { item.row.remove(); rows.delete(key); }
  }
  async function loadWords() {
    const locale = language;
    if (!catalogs.has(locale)) {
      const response = await fetch(new URL(`i18n/contacts/${locale}.json`, assetBase), { credentials:'omit', redirect:'error' });
      if (!response.ok) throw new Error(text('unavailable'));
      catalogs.set(locale, await response.json());
    }
    if (locale === language) words = catalogs.get(locale);
  }
  async function checked(response) {
    if (!response.ok) throw new Error((await response.text()).trim() || cText('unavailable'));
    return response;
  }
  async function mutate(path, payload, json = false) {
    const status = await (await checked(await apiFetch('/_beacon/api/status', {cache:'no-store'}))).json();
    if (!status.csrf_token) throw new Error(cText('unavailable'));
    const response = await checked(await apiFetch(path, { method:'POST', headers:{'Content-Type':'application/json','X-Beacon-CSRF':status.csrf_token}, body:JSON.stringify(payload) }));
    if (json && response.status === 200) return response.json();
    if (response.status !== 204) throw new Error(cText('unavailable'));
  }
  async function act(action) {
    if (busy || !operator()) return;
    busy = true; result = ''; resultError = ''; render();
    try { await action(); }
    catch (error) { resultError = error.message; resultLanguage = language; }
    finally { busy = false; render(); refresh(); }
  }
  function generate(format) {
    return act(async () => {
      const data = await (await checked(await apiFetch('/_beacon/api/contacts/invite?format=' + format, {cache:'no-store'}))).json();
      const valid = format === 'sms' ? data.format === 'sms' && data.text?.startsWith('BS1:') && Number.isSafeInteger(data.characters) && data.characters === data.text.length && data.characters <= 160 : data.text?.startsWith('beacon:invite:v1:') && typeof data.qr_png === 'string';
      if (!valid || !Number.isSafeInteger(data.expires_at)) throw new Error(cText('unavailable'));
      generated = { ...data, format }; inviteText.value = data.text; qr.hidden = format === 'sms';
      if (format === 'qr') qr.src = 'data:image/png;base64,' + data.qr_png; else qr.removeAttribute('src');
      invitation.hidden = false; result = format === 'sms' ? 'smsReady' : 'inviteReady';
    });
  }
  create.addEventListener('click', () => generate('qr'));
  createSMS.addEventListener('click', () => generate('sms'));
  createPhone.addEventListener('click', () => act(async () => {
    const data = await mutate('/_beacon/api/contacts/phone-invite', {}, true);
    const address = new URL(data.text);
    if (data.format !== 'phone' || address.protocol !== 'http:' || address.pathname !== '/_beacon/phone/' || address.username || address.password || address.search || !/^#join=[A-Za-z0-9_-]{43}$/.test(address.hash) || typeof data.qr_png !== 'string' || !Number.isSafeInteger(data.expires_at)) throw new Error(cText('unavailable'));
    generated = data;inviteText.value = data.text;qr.hidden = false;qr.src = 'data:image/png;base64,' + data.qr_png;invitation.hidden = false;result = 'phoneReady';inviteText.focus();
  }));
  lighthouse.addEventListener('change', render);
  loadLighthouses.addEventListener('click', () => act(async () => {
    const previous = lighthouse.value;
    lighthouse.replaceChildren(chooseLighthouse);
    const data = await (await checked(await apiFetch('/_beacon/api/contacts/spoken', {cache:'no-store'}))).json();
    if (!Array.isArray(data.lighthouses) || data.lighthouses.length > 4 || !data.lighthouses.every(key => typeof key === 'string' && /^[a-f0-9]{64}$/.test(key)) || new Set(data.lighthouses).size !== data.lighthouses.length) throw new Error(cText('unavailable'));
    for (const key of data.lighthouses) {
      const option = document.createElement('option'); option.value = key; option.textContent = key; lighthouse.append(option);
    }
    lighthouse.value = data.lighthouses.includes(previous) ? previous : '';
    result = data.lighthouses.length ? 'spokenLoaded' : 'spokenNone';
  }));
  offerSpoken.addEventListener('click', () => act(async () => {
    const data = await mutate('/_beacon/api/contacts/spoken/offer', {lighthouse:lighthouse.value}, true);
    if (data.format !== 'spoken' || typeof data.text !== 'string' || !/^[a-z]{3,8} [a-z]{3,8} [a-z]{3,8}$/.test(data.text) || !Number.isSafeInteger(data.expires_at) || data.expires_at <= Date.now()/1000 || data.expires_at > Date.now()/1000 + 120 || data.qr_png) throw new Error(cText('unavailable'));
    generated = data; spokenExpires = data.expires_at; inviteText.value = data.text; qr.hidden = true; qr.removeAttribute('src'); invitation.hidden = false; result = 'spokenReady';
    inviteText.focus();
  }));
  cancelSpoken.addEventListener('click', () => act(async () => {
    await mutate('/_beacon/api/contacts/spoken/cancel', {});
    spokenExpires = 0;
    if (generated?.format === 'spoken') { generated = undefined; inviteText.value = ''; invitation.hidden = true; }
    result = 'spokenStopped';
  }));
  spokenForm.addEventListener('submit', event => {
    event.preventDefault();
    act(async () => {
      await mutate('/_beacon/api/contacts/spoken/join', {lighthouse:lighthouse.value,words:spokenInput.value.trim(),petname:spokenName.value.trim()});
      spokenInput.value = ''; spokenName.value = ''; result = 'accepted';
    });
  });
  copy.addEventListener('click', async () => {
    try { await navigator.clipboard.writeText(inviteText.value); result = 'copied'; resultError = ''; }
    catch { result = 'copyFailed'; }
    render();
  });
  form.addEventListener('submit', event => {
    event.preventDefault();
    const value = input.value.trim(), petname = name.value.trim();
    act(async () => { await mutate('/_beacon/api/contacts/accept', {invite:value, petname}); input.value = ''; name.value = ''; result = 'accepted'; });
  });
  async function refresh() {
    clearTimeout(timer);
    controller?.abort();
    const current = ++version;
    if (activeArea !== 'people' || document.hidden) return;
    try {
      await loadWords();
      if (current !== version) return;
      render();
      if (!operator()) { contacts = []; phones = []; phoneFiles.clear(); lighthouse.replaceChildren(chooseLighthouse); failed = true; render(); return; }
      const requestController = new AbortController();
      controller = requestController;
      const requestedAt = performance.now();
      const timeout = setTimeout(() => requestController.abort(), 8000);
      let data;
      try {
        data = await (await checked(await apiFetch('/_beacon/api/contacts', {cache:'no-store',signal:controller.signal}))).json();
        const phoneData = await (await checked(await apiFetch('/_beacon/api/contacts/phones', {cache:'no-store',signal:controller.signal}))).json();
        if (!Array.isArray(phoneData.phones) || phoneData.phones.length > 32 || !phoneData.phones.every(p => /^[a-f0-9]{64}$/.test(p.public_key) && typeof p.name === 'string')) throw new Error(cText('unavailable'));
        if (current === version) phones = phoneData.phones;
        const fileFacts = new Map();
        if (phoneData.phones.length) {
          try {
            const response = await apiFetch('/_beacon/api/attachments',{cache:'no-store',signal:requestController.signal});
            const facts = response.ok ? await response.json() : null;
            if (Array.isArray(facts?.hosted) && facts.hosted.length <= 32 && facts.hosted.every(p => /^[a-f0-9]{64}$/.test(p.public_key) && ['files','bytes','active_sessions'].every(k => Number.isSafeInteger(p[k]) && p[k] >= 0))) for (const item of facts.hosted) fileFacts.set(item.public_key,item);
          } catch {}
        }
        if (current === version) phoneFiles = fileFacts;
      }
      finally { clearTimeout(timeout); }
      if (current !== version) return;
      if (!Array.isArray(data.contacts) || !data.contacts.every(c => /^[a-f0-9]{64}$/.test(c.public_key) && typeof c.safety_number === 'string' && typeof c.verified === 'boolean')) throw new Error(cText('unavailable'));
      contacts = data.contacts; failed = false; observed = requestedAt;
    } catch { if (current === version) {failed = true;phones = [];phoneFiles.clear();} }
    finally {
      if (current === version) { render(); timer = setTimeout(refresh,2000); }
    }
  }
  window.beaconContacts = {refresh};
})();
