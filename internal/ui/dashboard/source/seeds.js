// Private curator approvals load only with Network; all store calls use apiFetch.
(() => {
  const style = document.createElement('link');
  style.rel = 'stylesheet'; style.href = new URL('seeds.css', assetBase); document.head.append(style);
  const area = document.createElement('section');
  area.id = 'network-seeds'; area.className = 'surface seeds-card'; area.hidden = true;
  area.setAttribute('aria-labelledby', 'seeds-title'); document.querySelector('#network-paths').after(area);
  const nodes = {}, cards = new Map(), translations = new Map();
  let words, lists = [], review = null, reviewedText = '', reviewVersion = 0, renderedReview = '';
  let editSource = null, replacement = null;
  let controller, timer, version = 0, busy = false, stateKey = 'loading', detail = '';
  const root = '/_beacon/api/network/seeds';
  const say = (key, ...args) => (words?.[key] || key).replace(/\{(\d+)\}/g, (match, index) => index < args.length ? String(args[index]) : match);
  const set = (node, value) => { if (node.textContent !== value) node.textContent = value; };
  function add(tag, key, parent = area) { const node = document.createElement(tag); if (key) nodes[key] = node; parent.append(node); return node; }
  function operator() { try { return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || ''); } catch { return false; } }
  add('h2', 'title').id = 'seeds-title'; add('p', 'explanation');
  const state = add('p', 'state'); state.id = 'seeds-state'; state.setAttribute('role', 'status');
  const editor = add('section', 'editor'); editor.hidden = true; editor.setAttribute('aria-labelledby', 'seed-edit-title');
  add('h3', 'editTitle', editor).id = 'seed-edit-title'; add('p', 'editHelp', editor);
  const endpointsLabel = add('label', 'editEndpoints', editor); endpointsLabel.htmlFor = 'seed-endpoints';
  const endpointsInput = add('textarea', 'endpointsInput', editor); endpointsInput.id = 'seed-endpoints'; endpointsInput.rows = 4; endpointsInput.maxLength = 32768; endpointsInput.spellcheck = false; endpointsInput.autocomplete = 'off';
  const prepareEdit = add('button', 'prepareEdit', editor); prepareEdit.className = 'mini-button';
  const cancelEdit = add('button', 'cancelEdit', editor); cancelEdit.className = 'mini-button';
  const fileLabel = add('label', 'fileLabel'); fileLabel.htmlFor = 'seed-file';
  const file = add('input', 'file'); file.id = 'seed-file'; file.type = 'file'; file.accept = '.json,application/json';
  const inputLabel = add('label', 'inputLabel'); inputLabel.htmlFor = 'seed-input';
  const input = add('textarea', 'input'); input.id = 'seed-input'; input.rows = 5; input.maxLength = 32768; input.spellcheck = false; input.autocomplete = 'off';
  const reviewButton = add('button', 'reviewButton'); reviewButton.id = 'seed-review-button'; reviewButton.className = 'mini-button';
  const evidence = add('section', 'evidence'); evidence.id = 'seed-review'; evidence.hidden = true; evidence.setAttribute('aria-labelledby', 'seed-review-name');
  add('h3', 'reviewName', evidence).id = 'seed-review-name'; add('p', 'reviewStatus', evidence); add('p', 'reviewDates', evidence);
  add('h4', 'reviewSigners', evidence); add('ul', 'signers', evidence).id = 'seed-signers'; add('p', 'rolesHelp', evidence); add('ul', 'entries', evidence);
  const consent = add('label', 'consent'); consent.className = 'seed-consent';
  const confirm = add('input', 'confirm', consent); confirm.id = 'seed-confirm'; confirm.type = 'checkbox';
  add('span', 'confirmLabel', consent);
  const importButton = add('button', 'importButton'); importButton.id = 'seed-import'; importButton.className = 'mini-button';
  add('h3', 'approvedTitle'); const list = add('div', 'list'); list.id = 'seed-lists'; add('p', 'empty');
  function validReview(value) {
    const internet = value?.internet_endpoints === undefined ? [] : value.internet_endpoints;
    const from = value?.reach_from === undefined ? [] : value.reach_from;
    const resources = value?.resources === undefined ? [] : value.resources;
    return value && /^[a-f0-9]{64}$/.test(value.key) && /^[a-f0-9]{64}$/.test(value.digest) && typeof value.name === 'string' &&
      ['valid', 'expired', 'future'].every(key => typeof value[key] === 'boolean') &&
      ['issued_at', 'expires_at'].every(key => Number.isInteger(value[key]) && value[key] > 0) &&
      Array.isArray(from) && from.length <= 8 && from.every(prefix => typeof prefix === 'string' && prefix.length <= 64) &&
      Array.isArray(value.signers) && value.signers.length > 0 && value.signers.length <= 8 && value.signers.every(s => /^[a-f0-9]{64}$/.test(s.public_key) && typeof s.verified === 'boolean') &&
      Array.isArray(resources) && Array.isArray(value.entries) && Array.isArray(internet) && resources.every(validResource) && (!resources.length || !value.entries.length && !internet.length) &&
      Array.isArray(value.entries) && Array.isArray(internet) && value.entries.length + internet.length + resources.length > 0 && value.entries.length + internet.length + resources.length <= 32 && internet.every(endpoint => typeof endpoint === 'string' && endpoint.startsWith('wss://') && endpoint.length <= 2048) && value.entries.every(e => /^[a-f0-9]{64}$/.test(e.public_key) && typeof e.peer_id === 'string' && typeof e.network_bucket === 'string' && (e.reach_scope === undefined || ['own_network', 'domestic', 'abroad'].includes(e.reach_scope)) && Array.isArray(e.addresses) && e.addresses.length <= 8 && e.addresses.every(a => typeof a === 'string') && Array.isArray(e.roles) && e.roles.every(role => ['mailbox', 'observation', 'relay', 'rendezvous'].includes(role)));
  }
  function validResource(value) {
    const address = url => typeof url === 'string' && url.startsWith('https://') && url.length <= 2048;
    const component = word => typeof word === 'string' && /^[a-zA-Z0-9._-]{1,64}$/.test(word) && word !== '.' && word !== '..';
    if (!value || !component(value.name) || !address(value.url) || !Number.isSafeInteger(value.max_bytes) || value.max_bytes <= 0 || value.max_bytes > 1073741824) return false;
    if (value.redirects !== undefined && (!Array.isArray(value.redirects) || value.redirects.length > 3 || !value.redirects.every(address))) return false;
    if (value.purpose === 'runtime') return component(value.version) && component(value.os) && component(value.arch) && /^[a-f0-9]{64}$/.test(value.sha256) && !value.release_prefix;
    return value.purpose === 'updates' && value.name === 'beacon' && !value.version && !value.os && !value.arch && !value.sha256 && value.max_bytes <= 65536 && address(value.release_prefix) && value.release_prefix.endsWith('/');
  }
  function signers(parent, values) {
    parent.replaceChildren(...values.map(value => {
      const row = document.createElement('li'), status = document.createElement('span'), key = document.createElement('code');
      status.textContent = `${value.verified ? '✓' : '×'} ${say(value.verified ? 'signatureValid' : 'signatureInvalid')}: `;
      key.textContent = value.public_key; row.append(status, key); return row;
    }));
  }
  function entries(parent, values, internet = [], from = [], resources = []) {
    parent.replaceChildren(...values.map(value => {
      const row = document.createElement('li');
      for (const [label, content] of [['computerKey', value.public_key], ['computerID', value.peer_id], ['addresses', value.addresses.join('\n')]]) {
        const line = document.createElement('p'), heading = document.createElement('span'), code = document.createElement('code');
        heading.textContent = say(label) + ': '; code.textContent = content; line.append(heading, code); row.append(line);
      }
      const roles = document.createElement('p'); roles.textContent = say('roles', value.roles.map(role => say('role_' + role)).join(' · ')); row.append(roles);
      if (value.network_bucket) { const bucket = document.createElement('p'); bucket.textContent = say('networkGroup', value.network_bucket); row.append(bucket); }
      if (value.reach_scope) { const scope = document.createElement('p'); scope.className = 'seed-reach-scope'; scope.textContent = say('reachScope', say('reach_' + value.reach_scope)); row.append(scope); }
      return row;
    }), ...internet.map(endpoint => {
      const row = document.createElement('li'), label = document.createElement('p'), code = document.createElement('code');
      row.className = 'seed-internet-address'; label.textContent = say('internetAddresses'); code.textContent = endpoint; row.append(label, code); return row;
    }), ...resources.map(value => {
      const row = document.createElement('li'), title = document.createElement('p');
      row.className = 'seed-resource';
      title.textContent = value.purpose === 'runtime' ? say('resourceRuntime', value.name, value.version, value.os, value.arch) : say('resourceUpdates', value.name);
      row.append(title);
      for (const [label, content] of [['resourceURL', value.url], ['resourceRedirects', value.redirects?.join('\n')], ['resourceSHA256', value.sha256], ['resourceRelease', value.release_prefix]]) {
        if (!content) continue;
        const line = document.createElement('p'), heading = document.createElement('span'), code = document.createElement('code');
        heading.textContent = say(label) + ': '; code.textContent = content; line.append(heading, code); row.append(line);
      }
      const limit = document.createElement('p'); limit.textContent = say('resourceLimit', value.max_bytes); row.append(limit);
      return row;
    }));
    if (from.length) {
      const row = document.createElement('li'), label = document.createElement('p'), code = document.createElement('code'), help = document.createElement('p');
      row.className = 'seed-reach-from'; label.textContent = say('reachFrom'); code.textContent = from.join('\n'); help.textContent = say('reachHelp'); row.append(label, code, help); parent.prepend(row);
    }
  }
  const date = value => Number.isSafeInteger(value) && Number.isFinite(new Date(value * 1000).getTime()) ? timestamp(value) : say('dateUnavailable');
  const dates = value => say('dates', date(value.issued_at), date(value.expires_at));
  function renderReview() {
    const current = review?.valid && review.expires_at > Date.now() / 1000 && reviewedText === input.value;
    evidence.hidden = !review || !operator();
    const key = `${review?.digest}:${language}:${!!current}`;
    if (review && renderedReview !== key) {
      renderedReview = key;
      set(nodes.reviewName, review.name); set(nodes.reviewDates, dates(review));
      set(nodes.reviewStatus, `${current ? '✓' : '×'} ${say(current ? 'valid' : review.expired || review.expires_at <= Date.now() / 1000 ? 'expired' : review.future ? 'future' : 'invalid')}`);
      set(nodes.reviewSigners, say('signers')); set(nodes.rolesHelp, say(review.resources?.length ? 'resourcesHelp' : 'rolesHelp'));
      signers(nodes.signers, review.signers); entries(nodes.entries, review.entries, review.internet_endpoints, review.reach_from, review.resources);
    }
    confirm.disabled = !current || busy || !operator();
    importButton.disabled = confirm.disabled || !confirm.checked;
  }
  function makeCard(key) {
    const card = { root: document.createElement('article') };
    card.root.dataset.key = key;
    for (const [name, tag] of [['title', 'h4'], ['enabled', 'p'], ['dates', 'p'], ['signerTitle', 'p'], ['signers', 'ul'], ['help', 'p'], ['details', 'details']]) { card[name] = document.createElement(tag); card.root.append(card[name]); }
    card.enabled.className = 'seed-enabled';
    card.summary = document.createElement('summary'); card.entryList = document.createElement('ul'); card.details.append(card.summary, card.entryList);
    const actions = document.createElement('div'); actions.className = 'seed-actions'; card.root.append(actions);
    for (const name of ['toggle', 'export', 'edit']) { card[name] = document.createElement('button'); card[name].className = 'mini-button'; card[name].dataset.seedAction = name; actions.append(card[name]); }
    card.edit.addEventListener('click', () => {
      if (busy || !operator()) return;
      editSource = { key, digest: card.value.digest, name: card.value.name };
      endpointsInput.value = card.value.internet_endpoints.join('\n'); input.value = ''; invalidate(); endpointsInput.focus();
    });
    card.toggle.addEventListener('click', () => perform('saving', async () => {
      const saved = await post('/enabled', { key, enabled: !card.value.enabled });
      if (!validReview(saved)) throw new Error(say('unavailable'));
      lists = lists.map(value => value.key === key ? saved : value);
    }, 'saved'));
    card.export.addEventListener('click', () => perform('loading', async () => {
      const response = await apiFetch(`${root}/export?key=${encodeURIComponent(key)}`, { cache: 'no-store', signal: AbortSignal.timeout(8000) });
      if (!response.ok) throw new Error(await response.text());
      const wire = await response.text(); if (new TextEncoder().encode(wire).length > 32768 || !JSON.parse(wire).manifest) throw new Error(say('errorBundle'));
      const url = URL.createObjectURL(new Blob([wire], { type: 'application/json' }));
      const anchor = document.createElement('a'); anchor.href = url; anchor.download = 'beacon-seeds.json'; document.body.append(anchor); anchor.click(); anchor.remove(); setTimeout(() => URL.revokeObjectURL(url), 1000);
    }, 'exported'));
    return card;
  }
  function render() {
    area.hidden = !words; if (!words) return;
    const authorized = operator();
    for (const key of ['title', 'explanation', 'fileLabel', 'inputLabel', 'reviewButton', 'confirmLabel', 'importButton', 'approvedTitle']) set(nodes[key], say(key));
    editor.hidden = !authorized || !editSource;
    set(nodes.editTitle, say('editTitle', editSource?.name || ''));
    for (const key of ['editHelp', 'editEndpoints', 'prepareEdit', 'cancelEdit']) set(nodes[key], say(key));
    endpointsInput.readOnly = busy || !authorized; prepareEdit.disabled = busy || !authorized || !endpointsInput.value.trim(); cancelEdit.disabled = busy;
    set(state, !authorized ? say('operatorOnly') : detail || (stateKey ? say(stateKey) : ''));
    file.disabled = busy || !authorized; input.readOnly = busy || !authorized;
    reviewButton.disabled = busy || !authorized || !input.value.trim();
    set(nodes.empty, say('none')); nodes.empty.hidden = !authorized || lists.length > 0;
    nodes.approvedTitle.hidden = !authorized; list.hidden = !authorized;
    const keys = new Set(authorized ? lists.map(value => value.key) : []);
    for (const [key, card] of cards) if (!keys.has(key)) { card.root.remove(); cards.delete(key); }
    if (authorized) lists.forEach((value, index) => {
      let card = cards.get(value.key); if (!card) { card = makeCard(value.key); cards.set(value.key, card); }
      card.value = value;
      if (list.children[index] !== card.root) list.insertBefore(card.root, list.children[index] || null);
      set(card.title, value.name); set(card.enabled, value.installed === false ? say('includedOnly') : `${value.enabled ? '●' : '○'} ${say(value.enabled ? 'enabled' : 'disabled')}`); set(card.dates, dates(value));
      set(card.toggle, say(value.enabled ? 'disable' : 'enable')); set(card.export, say('export'));
      card.toggle.disabled = busy || value.installed === false || !value.enabled && !value.valid; card.export.disabled = busy;
      set(card.edit, say('edit')); card.edit.hidden = !value.internet_endpoints?.length || value.entries.length > 0 || value.resources?.length > 0 || value.reach_from?.length > 0; card.edit.disabled = busy;
      if (card.evidence !== `${value.digest}:${language}:${value.valid}`) {
        card.evidence = `${value.digest}:${language}:${value.valid}`;
        set(card.signerTitle, say('signers')); signers(card.signers, value.signers); set(card.help, say(value.expired ? 'expired' : value.future ? 'future' : value.resources?.length ? 'resourcesHelp' : 'rolesHelp'));
        set(card.summary, value.resources?.length ? say('resourceSources', value.resources.length) : value.internet_endpoints?.length ? say('introductions', value.entries.length, value.internet_endpoints.length) : say('computers', value.entries.length)); entries(card.entryList, value.entries, value.internet_endpoints, value.reach_from, value.resources);
      }
    });
    renderReview();
  }
  function invalidate() { reviewVersion++; review = null; replacement = null; reviewedText = ''; renderedReview = ''; confirm.checked = false; stateKey = ''; detail = ''; render(); }
  input.addEventListener('input', invalidate);
  endpointsInput.addEventListener('input', invalidate);
  cancelEdit.addEventListener('click', () => { editSource = null; input.value = ''; invalidate(); });
  prepareEdit.addEventListener('click', () => perform('preparingEdit', async () => {
    if (!editSource) return;
    const source = { ...editSource }, current = reviewVersion, text = endpointsInput.value;
    const endpoints = text.split(/\r?\n/).map(value => value.trim()).filter(Boolean);
    if (!endpoints.length || endpoints.length > 32) throw new Error(say('errorBundle'));
    const bundle = await post('/edit', { key: source.key, digest: source.digest, endpoints });
    const wire = JSON.stringify(bundle), value = await post('/review', {}, wire);
    if (current !== reviewVersion || text !== endpointsInput.value) return;
    if (!validReview(value)) throw new Error(say('unavailable'));
    input.value = wire; review = value; reviewedText = wire; renderedReview = ''; confirm.checked = false;
    replacement = { key: source.key, digest: source.digest, text: wire };
  }, 'editPrepared'));
  confirm.addEventListener('change', render);
  file.addEventListener('change', async () => {
    invalidate(); const current = reviewVersion, selected = file.files[0]; if (!selected) return;
    try {
      if (selected.size > 32769) throw new Error(say('errorBundle'));
      const wire = (await selected.text()).trim(); if (current !== reviewVersion) return;
      if (new TextEncoder().encode(wire).length > 32768) throw new Error(say('errorBundle'));
      input.value = wire; invalidate();
    } catch (error) { if (current === reviewVersion) { detail = error.message; render(); } }
  });
  async function post(path, payload, rawBundle) {
    const statusResponse = await apiFetch('/_beacon/api/status', { cache: 'no-store', signal: AbortSignal.timeout(8000) });
    if (!statusResponse.ok) throw new Error(say('unavailable'));
    const status = await statusResponse.json(); if (typeof status.csrf_token !== 'string' || !status.csrf_token) throw new Error(say('unavailable'));
    // Keep signed input as a raw JSON value. Parsing and re-encoding it would
    // discard duplicate keys before the authoritative strict verifier saw them.
    let body = JSON.stringify(payload);
    if (rawBundle !== undefined) {
      JSON.parse(rawBundle);
      const extra = Object.entries(payload).map(([key, value]) => `${JSON.stringify(key)}:${JSON.stringify(value)}`).join(',');
      body = `{"bundle":${rawBundle}${extra ? ',' + extra : ''}}`;
    }
    const response = await apiFetch(root + path, { method: 'POST', signal: AbortSignal.timeout(8000), headers: { 'Content-Type': 'application/json', 'X-Beacon-CSRF': status.csrf_token }, body });
    if (!response.ok) throw new Error(await response.text()); return response.json();
  }
  async function perform(working, action, completed) {
    if (busy || !operator()) return;
    busy = true; stateKey = working; detail = ''; const locale = language; render();
    try { await action(); stateKey = completed; }
    catch (error) { stateKey = 'unavailable'; detail = locale === language ? error.message : ''; }
    finally { busy = false; render(); refresh(); }
  }
  reviewButton.addEventListener('click', () => perform('reviewing', async () => {
    const wire = input.value, current = reviewVersion;
    review = null; confirm.checked = false;
    if (new TextEncoder().encode(wire).length > 32768) throw new Error(say('errorBundle'));
    try { JSON.parse(wire); } catch { throw new Error(say('errorBundle')); }
    const value = await post('/review', {}, wire);
    if (current !== reviewVersion || wire !== input.value) return;
    if (!validReview(value)) throw new Error(say('unavailable'));
    review = value; reviewedText = wire; renderedReview = '';
  }, ''));
  importButton.addEventListener('click', () => {
    if (importButton.disabled || !review || reviewedText !== input.value) return;
    perform('importing', async () => {
      const source = replacement?.text === reviewedText ? { replaces: replacement.key, replaces_digest: replacement.digest } : {};
      await post('/import', { digest: review.digest, confirmed: confirm.checked, ...source }, reviewedText);
      replacement = null; editSource = null;
      review = null; confirm.checked = false; reviewedText = ''; renderedReview = '';
    }, 'imported');
  });
  async function refresh() {
    clearTimeout(timer); controller?.abort(); const current = ++version;
    if (document.hidden || activeArea !== 'network') return;
    const owned = new AbortController(); controller = owned; const timeout = setTimeout(() => owned.abort(), 8000); const locale = language;
    try {
      if (!translations.has(locale)) {
        const response = await fetch(new URL(`i18n/seeds/${locale}.json`, assetBase), { signal: owned.signal, credentials: 'omit', redirect: 'error' });
        if (!response.ok) throw new Error('unavailable'); const table = await response.json();
        if (!table || !Object.values(table).every(value => typeof value === 'string' && value)) throw new Error('unavailable'); translations.set(locale, table);
      }
      if (current !== version) return; words = translations.get(locale);
      if (operator()) {
        if (!busy) {
          const response = await apiFetch(root, { cache: 'no-store', signal: owned.signal }); if (!response.ok) throw new Error('unavailable');
          const data = await response.json(); if (!Array.isArray(data.lists) || data.lists.length > 9 || !data.lists.every(value => validReview(value) && typeof value.enabled === 'boolean')) throw new Error('unavailable');
          if (current !== version) return; lists = data.lists;
        }
      } else { lists = []; review = null; confirm.checked = false; }
      if (!busy && (stateKey === 'loading' || stateKey === 'unavailable' && !detail)) { stateKey = ''; detail = ''; }
    } catch { if (current === version) { lists = []; if (!busy) stateKey = 'unavailable'; } }
    finally {
      clearTimeout(timeout);
      if (current === version) { render(); if (!document.hidden && activeArea === 'network') timer = setTimeout(refresh, 2000); }
    }
  }
  // External notifications only synchronize visibility/language. One owned
  // timer polls data; Network's independent timer cannot duplicate that work.
  let view = '';
  window.beaconSeeds = { refresh() {
    const next = `${activeArea}:${language}:${document.hidden}`;
    if (next !== view) { view = next; refresh(); }
  } };
})();
