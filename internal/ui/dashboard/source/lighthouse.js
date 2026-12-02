// Explicit session permission; displayed state comes from the live Links owner.
(() => {
  const endpoint = '/_beacon/api/network/lighthouse', catalogs = new Map(), nodes = {};
  const style = document.createElement('link'); style.rel = 'stylesheet'; style.href = new URL('lighthouse.css', assetBase); document.head.append(style);
  const root = document.createElement('section'); root.id = 'network-lighthouse'; root.className = 'surface lighthouse-card'; root.hidden = true; root.setAttribute('aria-labelledby', 'lighthouse-title');
  document.querySelector('#area-network').append(root);
  function node(tag, key, parent, className) { const value = document.createElement(tag); nodes[key] = value; if (className) value.className = className; parent.append(value); return value; }
  node('h2', 'title', root).id = 'lighthouse-title'; node('p', 'intro', root); node('p', 'scope', root); node('p', 'policy', root);
  const form = node('form', 'form', root); form.id = 'lighthouse-form';
  const label = node('label', 'label', form, 'lighthouse-consent');
  const confirmation = node('input', 'confirmation', label); confirmation.type = 'checkbox'; confirmation.id = 'lighthouse-confirm'; confirmation.setAttribute('aria-describedby', 'lighthouse-scope'); nodes.scope.id = 'lighthouse-scope';
  node('span', 'consent', label);
  const start = node('button', 'start', form, 'primary-button'); start.type = 'submit'; start.id = 'lighthouse-start';
  const stop = node('button', 'stop', root, 'mini-button'); stop.type = 'button'; stop.id = 'lighthouse-stop';
  const state = node('p', 'state', root); state.id = 'lighthouse-state'; state.setAttribute('role', 'status');
  node('p', 'detail', root); node('p', 'counts', root); node('p', 'otherRoles', root); node('p', 'invite', root);
  let words, snapshot, controller, timer, version = 0, acting = false, note = '', detail = '', context = '';
  const operator = () => { try { return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || ''); } catch { return false; } };
  const say = (key, ...args) => (words?.[key] || key).replace(/\{(\d+)\}/g, (value, index) => index < args.length ? String(args[index]) : value);
  const set = (element, value) => { if (element.textContent !== String(value)) element.textContent = String(value); };
  const integer = value => Number.isSafeInteger(value) && value >= 0;
  const number = value => new Intl.NumberFormat(language === 'bn' ? 'bn-Latn' : 'en', {numberingSystem: 'latn'}).format(value);
  function valid(value) {
    return value && value.role === 'rendezvous' && ['available', 'enabled', 'active', 'wan_allowed'].every(key => typeof value[key] === 'boolean') &&
      ['generation', 'active_generation', 'connection_limit', 'connections', 'wan_connections'].every(key => integer(value[key])) && [32, 512].includes(value.connection_limit) && value.connections <= 512 && value.wan_connections <= value.connections &&
      (value.active ? value.enabled && value.available && value.generation > 0 && value.active_generation === value.generation && value.connection_limit === 512 && value.records?.available === true : value.active_generation === 0);
  }
  function render() {
    if (!words) return; root.hidden = false;
    for (const key of ['title', 'intro', 'scope', 'policy', 'consent', 'start', 'stop', 'otherRoles', 'invite']) set(nodes[key], say(key));
    const own = operator(), enabled = !!snapshot?.enabled;
    form.hidden = !own || !snapshot?.available || enabled || snapshot.connection_limit === 512;
    confirmation.disabled = acting; start.disabled = acting || !confirmation.checked || !own || !snapshot?.available;
    stop.hidden = !own || !enabled && snapshot?.connection_limit !== 512; stop.disabled = acting || !enabled;
    root.setAttribute('aria-busy', String(acting));
    let key = !own ? 'operatorOnly' : !snapshot ? 'unavailable' : !enabled && snapshot.connection_limit === 512 ? 'stopping' : !enabled ? 'off' : snapshot.active ? snapshot.wan_allowed ? 'active' : 'activeLAN' : !snapshot.wan_allowed ? 'paused' : !snapshot.available ? 'unavailable' : 'starting';
    if (note) key = note;
    set(state, say(key)); set(nodes.detail, detail);
    nodes.counts.hidden = !own || !snapshot; if (snapshot) set(nodes.counts, say('counts', number(snapshot.connections), number(snapshot.connection_limit)));
    nodes.invite.hidden = !snapshot?.active || !own;
  }
  async function json(response) {
    if (!response.ok) { const message = await response.text(); throw new Error(message.length <= 4096 ? message : say('unavailable')); }
    return response.json();
  }
  async function refresh() {
    clearTimeout(timer); controller?.abort(); const current = ++version;
    if (document.hidden || activeArea !== 'network') return;
    const owned = new AbortController(); controller = owned; const locale = language;
    const timeout = setTimeout(() => owned.abort(), 5000);
    try {
      if (!catalogs.has(locale)) {
        const copy = await json(await fetch(new URL(`i18n/lighthouse/${locale}.json`, assetBase), {signal: owned.signal, credentials: 'omit', redirect: 'error'}));
        if (!copy?.title || !copy.consent || !Object.values(copy).every(value => typeof value === 'string' && value)) throw new Error('unavailable');
        catalogs.set(locale, copy);
      }
      if (current !== version) return; words = catalogs.get(locale);
      if (!operator()) { snapshot = null; note = ''; detail = ''; return; }
      const value = await json(await apiFetch(endpoint, {cache: 'no-store', signal: owned.signal}));
      if (!valid(value)) throw new Error(say('unavailable'));
      if (current !== version) return; snapshot = value;
      if (note === 'unavailable' || note === 'failed') { note = ''; detail = ''; }
    } catch (error) { if (current === version) { snapshot = null; note = 'unavailable'; detail = !owned.signal.aborted && locale === language ? error.message : ''; } }
    finally { clearTimeout(timeout); if (current === version) { render(); if (operator() && activeArea === 'network' && !document.hidden) timer = setTimeout(refresh, 2000); } }
  }
  async function act(action) {
    const locale = language; acting = true; note = ''; detail = ''; render();
    try {
      const status = await json(await apiFetch('/_beacon/api/status', {cache: 'no-store', signal: AbortSignal.timeout(5000)}));
      if (typeof status.csrf_token !== 'string' || !status.csrf_token) throw new Error(say('unavailable'));
      const response = await apiFetch(endpoint + '/' + action, {method: 'POST', cache: 'no-store', signal: AbortSignal.timeout(5000), headers: {'Content-Type': 'application/json', 'X-Beacon-CSRF': status.csrf_token}, body: JSON.stringify(action === 'start' ? {role: 'rendezvous', confirmed: true} : {})});
      const accepted = await json(response);
      if (response.status !== 202 || !valid(accepted) || accepted.enabled !== (action === 'start')) throw new Error(say('unavailable'));
      confirmation.checked = false; snapshot = accepted; await refresh();
    } catch (error) { note = 'failed'; detail = locale === language ? error.message : ''; }
    finally { acting = false; render(); }
  }
  confirmation.addEventListener('change', render);
  form.addEventListener('submit', event => { event.preventDefault(); if (!acting && operator() && snapshot?.available && !snapshot.enabled && confirmation.checked) act('start'); });
  stop.addEventListener('click', () => { if (!acting && operator() && snapshot?.enabled) act('stop'); });
  const update = () => {
    const next = `${activeArea}:${language}:${document.hidden}:${operator()}`;
    if (next !== context) { context = next; snapshot = null; note = ''; detail = ''; refresh(); }
  };
  document.addEventListener('visibilitychange', update);
  window.beaconLighthouse = {refresh: update};
})();
