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
  const list = add('div', 'list');
  list.id = 'contacts-list';
  list.className = 'people-list';
  const rows = new Map(), catalogs = new Map();
  const discoveredTitle = document.createElement('h2');
  document.querySelector('#people-list').before(discoveredTitle);
  let words, contacts = [], failed = false, busy = false, timer, controller, version = 0, observed = 0, result = '', resultError = '', resultLanguage = '', generated;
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
    discoveredTitle.textContent = cText('discoveredTitle');
    for (const key of ['title', 'explanation', 'create', 'createSMS', 'inviteLabel', 'nameLabel', 'nameHelp', 'sessionPermission', 'accept']) elements[key].textContent = cText(key);
    elements.inviteTitle.textContent = cText(generated?.format === 'sms' ? 'smsTitle' : 'inviteTitle');
    copy.textContent = cText(generated?.format === 'sms' ? 'copySMS' : 'copy');
    qr.alt = cText('qrAlt');
    const canChange = operator() && !busy;
    create.disabled = createSMS.disabled = accept.disabled = input.disabled = name.disabled = !canChange;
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
  async function mutate(path, payload) {
    const status = await (await checked(await apiFetch('/_beacon/api/status', {cache:'no-store'}))).json();
    if (!status.csrf_token) throw new Error(cText('unavailable'));
    const response = await checked(await apiFetch(path, { method:'POST', headers:{'Content-Type':'application/json','X-Beacon-CSRF':status.csrf_token}, body:JSON.stringify(payload) }));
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
      if (!operator()) { contacts = []; failed = true; render(); return; }
      const requestController = new AbortController();
      controller = requestController;
      const requestedAt = performance.now();
      const timeout = setTimeout(() => requestController.abort(), 8000);
      let data;
      try { data = await (await checked(await apiFetch('/_beacon/api/contacts', {cache:'no-store',signal:controller.signal}))).json(); }
      finally { clearTimeout(timeout); }
      if (current !== version) return;
      if (!Array.isArray(data.contacts) || !data.contacts.every(c => /^[a-f0-9]{64}$/.test(c.public_key) && typeof c.safety_number === 'string' && typeof c.verified === 'boolean')) throw new Error(cText('unavailable'));
      contacts = data.contacts; failed = false; observed = requestedAt;
    } catch { if (current === version) failed = true; }
    finally {
      if (current === version) { render(); timer = setTimeout(refresh,2000); }
    }
  }
  window.beaconContacts = {refresh};
})();
