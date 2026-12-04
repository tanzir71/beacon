// Specific session choices and local address evidence from the actual Links owner.
(() => {
  const endpoint = '/_beacon/api/network/lighthouse', catalogs = new Map(), nodes = {}, roles = {};
  const style = document.createElement('link'); style.rel = 'stylesheet'; style.href = new URL('lighthouse.css', assetBase); document.head.append(style);
  const root = document.createElement('section'); root.id = 'network-lighthouse'; root.className = 'surface lighthouse-card'; root.hidden = true; root.setAttribute('aria-labelledby', 'lighthouse-title'); document.querySelector('#area-network').append(root);
  function node(tag, parent, id, className) { const value = document.createElement(tag); if (id) value.id = id; if (className) value.className = className; parent.append(value); return value; }
  for (const key of ['title', 'intro', 'policy']) nodes[key] = node(key === 'title' ? 'h2' : 'p', root, key === 'title' ? 'lighthouse-title' : '');
  function role(id, prefix, copyPrefix) {
    const group = node('div', root, '', 'lighthouse-role'), title = node('h3', group), scope = node('p', group, prefix + '-scope');
    const form = node('form', group, prefix + '-form'), label = node('label', form, '', 'lighthouse-consent');
    const confirmation = node('input', label, prefix + '-confirm'); confirmation.type = 'checkbox'; confirmation.setAttribute('aria-describedby', scope.id);
    const consent = node('span', label), start = node('button', form, prefix + '-start', 'primary-button'); start.type = 'submit';
    const stop = node('button', group, prefix + '-stop', 'mini-button'); stop.type = 'button';
    const state = node('p', group, prefix + '-state'); state.setAttribute('role', 'status');
    roles[id] = {group, title, scope, form, confirmation, consent, start, stop, state, copyPrefix};
    confirmation.addEventListener('change', render);
    form.addEventListener('submit', event => { event.preventDefault(); if (!acting && operator() && snapshot?.available && !snapshot.roles.includes(id) && confirmation.checked) act('start', id); });
    stop.addEventListener('click', () => { if (!acting && operator() && snapshot?.roles.includes(id)) act('stop', id); });
  }
  role('rendezvous', 'lighthouse', '');
  role('observation', 'lighthouse-observation', 'observer');
  role('relay', 'lighthouse-relay', 'relay');
  role('mailbox', 'lighthouse-mailbox', 'mailbox');
  nodes.relayLimits = node('p', roles.relay.group, 'lighthouse-relay-limits');
  for (const key of ['detail', 'counts', 'otherRoles', 'invite']) nodes[key] = node('p', root);
  const check = node('div', root, 'lighthouse-address-check', 'lighthouse-role');
  for (const key of ['checkTitle', 'checkExplanation', 'checkState', 'observed', 'verified', 'checked']) nodes[key] = node(key === 'checkTitle' ? 'h3' : 'p', check, key === 'checkState' ? 'lighthouse-check-state' : '');
  nodes.checkState.setAttribute('role', 'status');
  const routerRoot = node('section', document.querySelector('#area-network'), 'network-router', 'surface lighthouse-card');
  routerRoot.hidden = true; routerRoot.setAttribute('aria-labelledby', 'router-title');
  const mapping = {};
  mapping.title = node('h2', routerRoot, 'router-title'); mapping.scope = node('p', routerRoot, 'router-scope');
  mapping.form = node('form', routerRoot, 'router-form');
  const routerLabel = node('label', mapping.form, '', 'lighthouse-consent');
  mapping.confirmation = node('input', routerLabel, 'router-confirm'); mapping.confirmation.type = 'checkbox'; mapping.confirmation.setAttribute('aria-describedby', 'router-scope');
  mapping.consent = node('span', routerLabel); mapping.start = node('button', mapping.form, 'router-start', 'primary-button'); mapping.start.type = 'submit';
  mapping.stop = node('button', routerRoot, 'router-stop', 'mini-button'); mapping.stop.type = 'button';
  mapping.state = node('p', routerRoot, 'router-state'); mapping.state.setAttribute('role', 'status'); mapping.detail = node('p', routerRoot);
  mapping.confirmation.addEventListener('change', render);
  mapping.form.addEventListener('submit', event => { event.preventDefault(); if (!acting && operator() && routerSnapshot?.available && routerSnapshot.wan_allowed && !routerSnapshot.enabled && mapping.confirmation.checked) actRouter('start'); });
  mapping.stop.addEventListener('click', () => { if (!acting && operator() && routerSnapshot?.enabled) actRouter('stop'); });
  let words, snapshot, routerSnapshot, controller, timer, version = 0, acting = false, note = '', detail = '', routerNote = '', routerDetail = '', context = '';
  const operator = () => { try { return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || ''); } catch { return false; } };
  const say = (key, ...args) => (words?.[key] || key).replace(/\{(\d+)\}/g, (value, index) => index < args.length ? String(args[index]) : value);
  const set = (element, value) => { if (element.textContent !== String(value)) element.textContent = String(value); };
  const integer = value => Number.isSafeInteger(value) && value >= 0;
  const number = value => new Intl.NumberFormat(language === 'bn' ? 'bn-Latn' : 'en', {numberingSystem: 'latn'}).format(value);
  const roleSet = value => Array.isArray(value) && value.length <= 4 && value.every((role, index) => Object.hasOwn(roles, role) && (!index || role > value[index - 1]));
  const address = value => typeof value === 'string' && value.length <= 512 && /^\/ip[46]\/[^/]+\/(?:tcp\/\d+|udp\/\d+\/quic-v1)$/.test(value);
  function validRouter(value) {
    return value && ['available', 'enabled', 'wan_allowed', 'active'].every(key => typeof value[key] === 'boolean') &&
      ['generation', 'active_generation', 'mappings', 'owned'].every(key => integer(value[key])) && value.mapping_limit === 4 && value.lease_seconds === 60 &&
      value.mappings <= value.owned && value.owned <= 4 && value.active === (value.mappings > 0) &&
      ['off', 'starting', 'searching', 'active', 'paused', 'unavailable', 'stopping'].includes(value.state) &&
      (value.active ? value.available && value.enabled && value.wan_allowed && value.state === 'active' && value.generation > 0 && value.active_generation === value.generation : value.active_generation === 0 && value.state !== 'active');
  }
  function valid(value) {
    if (!value || value.role !== 'rendezvous' || !roleSet(value.roles) || !roleSet(value.active_roles) || !['available', 'enabled', 'active', 'wan_allowed'].every(key => typeof value[key] === 'boolean') ||
      typeof value.mailbox_available !== 'boolean' || typeof value.mailbox_wan_allowed !== 'boolean' || value.active_roles.includes('mailbox') && !value.mailbox_available ||
      !['generation', 'active_generation', 'connection_limit', 'connections', 'wan_connections'].every(key => integer(value[key])) || ![32, 512].includes(value.connection_limit) || value.connections > 512 || value.wan_connections > value.connections ||
      value.enabled !== (value.roles.length > 0) || value.active !== (value.active_roles.length > 0) || value.active_roles.some(role => !value.roles.includes(role)) ||
      (value.active ? !value.available || value.generation === 0 || value.active_generation !== value.generation || value.connection_limit !== 512 || value.records?.available !== true : value.active_generation !== 0)) return false;
    const observation = value.observation;
    if (!observation || typeof observation.available !== 'boolean' || !['unknown', 'checking', 'blocked', 'refused', 'reachable', 'unreachable'].includes(observation.state) ||
      !['observed_at', 'checked_at', 'valid_until'].every(key => observation[key] === undefined || integer(observation[key])) ||
      observation.observed_address !== undefined && !address(observation.observed_address) || observation.address !== undefined && !address(observation.address)) return false;
    if (['reachable', 'unreachable', 'refused'].includes(observation.state) && !(observation.available && /^[a-f0-9]{64}$/.test(observation.observer || '') && observation.checked_at > 0 && observation.valid_until > observation.checked_at && (observation.state === 'refused' || address(observation.address)))) return false;
    const relay = value.relay, limits = relay?.limits;
    return relay && typeof relay.available === 'boolean' && ['reservations', 'circuits', 'refused', 'bytes'].every(key => integer(relay[key])) && relay.reservations <= 512 && relay.circuits <= 64 &&
      (!relay.available || limits && ['reservations', 'reservations_per_ip', 'reservations_per_asn', 'reservation_seconds', 'circuits_per_peer', 'circuit_seconds', 'bytes_per_direction', 'buffer_bytes'].every(key => integer(limits[key]) && limits[key] > 0) &&
        limits.reservations <= 512 && relay.reservations <= limits.reservations && limits.reservations_per_ip <= 8 && limits.reservations_per_asn <= 32 && limits.reservation_seconds <= 3600 && limits.circuits_per_peer <= 16 && limits.circuit_seconds <= 120 && limits.bytes_per_direction <= 134217728 && limits.buffer_bytes <= 2048);
  }
  function displayAddress(value) {
    const parts = value.split('/'), host = parts[1] === 'ip6' ? '[' + parts[2] + ']' : parts[2];
    return host + ':' + parts[4] + ' · ' + (parts[3] === 'udp' ? 'QUIC' : 'TCP');
  }
  function render() {
    if (!words) return; root.hidden = false;
    for (const key of ['title', 'intro', 'policy', 'otherRoles', 'invite', 'checkTitle', 'checkExplanation']) set(nodes[key], say(key));
    const own = operator();
    routerRoot.hidden = false; routerRoot.setAttribute('aria-busy', String(acting));
    for (const key of ['title', 'scope', 'consent', 'start', 'stop']) set(mapping[key], say('router' + key[0].toUpperCase() + key.slice(1)));
    const routerEnabled = !!routerSnapshot?.enabled;
    mapping.form.hidden = !own || !routerSnapshot?.available || routerEnabled;
    mapping.confirmation.disabled = acting;
    mapping.start.disabled = acting || !mapping.confirmation.checked || !own || !routerSnapshot?.available || !routerSnapshot.wan_allowed;
    mapping.stop.hidden = !own || !routerEnabled; mapping.stop.disabled = acting;
    const routerState = !own ? 'operatorOnly' : routerNote || (!routerSnapshot ? 'unknown' : routerSnapshot.state);
    set(mapping.state, say('router' + routerState[0].toUpperCase() + routerState.slice(1), number(routerSnapshot?.mappings || 0)));
    set(mapping.detail, routerDetail);
    for (const [id, row] of Object.entries(roles)) {
      const prefix = row.copyPrefix, enabled = !!snapshot?.roles.includes(id), active = !!snapshot?.active_roles.includes(id);
      for (const key of ['title', 'scope', 'consent', 'start', 'stop']) set(row[key], say(prefix ? prefix + key[0].toUpperCase() + key.slice(1) : key === 'title' ? 'rendezvousTitle' : key));
      row.form.hidden = !own || !snapshot?.available || enabled;
      row.confirmation.disabled = acting; row.start.disabled = acting || !row.confirmation.checked || !own || !snapshot?.available;
      row.stop.hidden = !own || !enabled; row.stop.disabled = acting;
      const wider = id === 'mailbox' ? snapshot?.mailbox_wan_allowed : snapshot?.wan_allowed;
      let key = !own ? 'operatorOnly' : !snapshot ? 'unavailable' : !enabled ? !snapshot.enabled && snapshot.connection_limit === 512 ? 'stopping' : 'off' : active ? wider ? 'active' : 'activeLAN' : !wider ? 'paused' : 'starting';
      if (id === 'observation' && ['off', 'active', 'activeLAN'].includes(key)) key = 'observer' + key[0].toUpperCase() + key.slice(1);
      if (id === 'relay' && ['off', 'active', 'activeLAN'].includes(key)) key = 'relay' + key[0].toUpperCase() + key.slice(1);
      if (id === 'mailbox' && ['off', 'active', 'activeLAN'].includes(key)) key = 'mailbox' + key[0].toUpperCase() + key.slice(1);
      set(row.state, say(note || key));
    }
    root.setAttribute('aria-busy', String(acting)); set(nodes.detail, detail);
    nodes.counts.hidden = !own || !snapshot; if (snapshot) set(nodes.counts, say('counts', number(snapshot.connections), number(snapshot.connection_limit)));
    nodes.invite.hidden = !snapshot?.active || !own;
    nodes.relayLimits.hidden = !own || !snapshot?.relay?.available;
    if (!nodes.relayLimits.hidden) {
      const relay = snapshot.relay;
      set(nodes.relayLimits, say('relayLimits', number(relay.reservations), number(relay.limits.reservations), number(relay.circuits), number(relay.limits.circuit_seconds), number(relay.limits.bytes_per_direction / 1048576)));
    }
    const evidence = own && snapshot?.observation?.available ? snapshot.observation : null;
    set(nodes.checkState, say('check' + (evidence?.state || 'unknown')[0].toUpperCase() + (evidence?.state || 'unknown').slice(1)));
    for (const key of ['observed', 'verified', 'checked']) nodes[key].hidden = true;
    if (evidence?.observed_address) { nodes.observed.hidden = false; set(nodes.observed, say('observed', displayAddress(evidence.observed_address))); }
    if (evidence?.address && ['reachable', 'unreachable'].includes(evidence.state)) { nodes.verified.hidden = false; set(nodes.verified, say('checkedAddress', displayAddress(evidence.address))); }
    if (evidence?.checked_at) { nodes.checked.hidden = false; const when = new Intl.DateTimeFormat(language === 'bn' ? 'bn-Latn' : 'en', {dateStyle: 'medium', timeStyle: 'short', numberingSystem: 'latn'}).format(evidence.checked_at * 1000); set(nodes.checked, say('checkedAt', when)); }
  }
  async function json(response) {
    if (!response.ok) { const message = await response.text(); throw new Error(message.length <= 4096 ? message : say('unavailable')); } return response.json();
  }
  async function refresh() {
    clearTimeout(timer); controller?.abort(); const current = ++version;
    if (document.hidden || activeArea !== 'network') return;
    const owned = new AbortController(); controller = owned; const locale = language, timeout = setTimeout(() => owned.abort(), 5000);
    try {
      if (!catalogs.has(locale)) {
        const copy = await json(await fetch(new URL('i18n/lighthouse/' + locale + '.json', assetBase), {signal: owned.signal, credentials: 'omit', redirect: 'error'}));
        if (!copy?.title || !copy.observerConsent || !copy.relayConsent || !copy.routerConsent || !copy.mailboxConsent || !Object.values(copy).every(value => typeof value === 'string' && value)) throw new Error('unavailable'); catalogs.set(locale, copy);
      }
      if (current !== version) return; words = catalogs.get(locale);
      if (!operator()) { snapshot = routerSnapshot = null; note = detail = routerNote = routerDetail = ''; return; }
      const read = async (path, validate) => { const value = await json(await apiFetch(path, {cache: 'no-store', signal: owned.signal})); if (!validate(value)) throw new Error(say('unavailable')); return value; };
      const [roleResult, routerResult] = await Promise.allSettled([read(endpoint, valid), read('/_beacon/api/network/router', validRouter)]);
      if (current !== version) return;
      if (roleResult.status === 'fulfilled') { snapshot = roleResult.value; if (note === 'unavailable' || note === 'failed') { note = ''; detail = ''; } }
      else { snapshot = null; note = 'unavailable'; detail = !owned.signal.aborted && locale === language ? roleResult.reason.message : ''; }
      if (routerResult.status === 'fulfilled') { routerSnapshot = routerResult.value; if (routerNote === 'unknown' || routerNote === 'failed') { routerNote = ''; routerDetail = ''; } }
      else { routerSnapshot = null; routerNote = 'unknown'; routerDetail = !owned.signal.aborted && locale === language ? routerResult.reason.message : ''; }
    } catch (error) { if (current === version) { snapshot = routerSnapshot = null; note = 'unavailable'; routerNote = 'unknown'; detail = routerDetail = !owned.signal.aborted && locale === language ? error.message : ''; } }
    finally { clearTimeout(timeout); if (current === version) { render(); if (operator() && activeArea === 'network' && !document.hidden) timer = setTimeout(refresh, 2000); } }
  }
  async function act(action, id) {
    const locale = language; acting = true; note = ''; detail = ''; render();
    try {
      const status = await json(await apiFetch('/_beacon/api/status', {cache: 'no-store', signal: AbortSignal.timeout(5000)}));
      if (typeof status.csrf_token !== 'string' || !status.csrf_token) throw new Error(say('unavailable'));
      const response = await apiFetch(endpoint + '/' + action, {method: 'POST', cache: 'no-store', signal: AbortSignal.timeout(5000), headers: {'Content-Type': 'application/json', 'X-Beacon-CSRF': status.csrf_token}, body: JSON.stringify(action === 'start' ? {role: id, confirmed: true} : {role: id})});
      const accepted = await json(response);
      if (response.status !== 202 || !valid(accepted) || accepted.roles.includes(id) !== (action === 'start')) throw new Error(say('unavailable'));
      roles[id].confirmation.checked = false; snapshot = accepted; await refresh();
    } catch (error) { note = 'failed'; detail = locale === language ? error.message : ''; }
    finally { acting = false; render(); }
  }
  async function actRouter(action) {
    const locale = language; acting = true; routerNote = routerDetail = ''; render();
    try {
      const status = await json(await apiFetch('/_beacon/api/status', {cache: 'no-store', signal: AbortSignal.timeout(5000)}));
      if (typeof status.csrf_token !== 'string' || !status.csrf_token) throw new Error(say('routerUnknown'));
      const response = await apiFetch('/_beacon/api/network/router/' + action, {method: 'POST', cache: 'no-store', signal: AbortSignal.timeout(5000), headers: {'Content-Type': 'application/json', 'X-Beacon-CSRF': status.csrf_token}, body: JSON.stringify(action === 'start' ? {confirmed: true} : {})});
      const accepted = await json(response);
      if (response.status !== 202 || !validRouter(accepted) || accepted.enabled !== (action === 'start')) throw new Error(say('routerUnknown'));
      mapping.confirmation.checked = false; routerSnapshot = accepted; await refresh();
    } catch (error) { routerNote = 'failed'; routerDetail = locale === language ? error.message : ''; }
    finally { acting = false; render(); }
  }
  const update = () => {
    const next = [activeArea, language, document.hidden, operator()].join(':');
    if (next !== context) { context = next; snapshot = routerSnapshot = null; note = detail = routerNote = routerDetail = ''; mapping.confirmation.checked = false; refresh(); }
  };
  document.addEventListener('visibilitychange', update); window.beaconLighthouse = {refresh: update};
})();
