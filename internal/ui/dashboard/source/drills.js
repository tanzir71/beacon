// One root-owned Internet-path practice operation; no saved setting is changed.
(() => {
  const endpoint = '/_beacon/api/drill', catalogs = new Map(), nodes = {};
  const style = document.createElement('link'); style.rel = 'stylesheet'; style.href = new URL('drills.css', assetBase); document.head.append(style);
  const root = document.createElement('section'); root.id = 'network-drill'; root.className = 'surface'; root.hidden = true; root.setAttribute('aria-labelledby', 'drill-title');
  document.querySelector('#area-network').append(root);
  function node(tag, key, parent, className) { const value = document.createElement(tag); nodes[key] = value; if (className) value.className = className; parent.append(value); return value; }
  node('h2', 'title', root).id = 'drill-title'; node('p', 'scope', root); node('p', 'settings', root, 'drill-help');
  const form = node('form', 'form', root, 'drill-form'); form.id = 'drill-form'; form.noValidate = true;
  const label = node('label', 'durationLabel', form); label.htmlFor = 'drill-duration';
  const duration = node('select', 'duration', form); duration.id = 'drill-duration';
  for (const minutes of [1, 5, 10]) { const option = node('option', 'minutes' + minutes, duration); option.value = String(minutes * 60); }
  const start = node('button', 'start', form, 'primary-button'); start.type = 'submit'; start.id = 'drill-start';
  node('p', 'continues', root, 'drill-help');
  const state = node('p', 'state', root); state.id = 'drill-state'; state.setAttribute('role', 'status');
  node('p', 'detail', root).id = 'drill-detail';
  const stop = node('button', 'stop', root, 'mini-button'); stop.type = 'button'; stop.id = 'drill-stop';
  const report = node('details', 'report', root); report.id = 'drill-report'; node('summary', 'reportTitle', report);
  const facts = node('dl', 'facts', report, 'drill-facts');
  for (const key of ['durationReport', 'before', 'after', 'connections']) { node('dt', key + 'Label', facts); node('dd', key + 'Value', facts); }
  node('p', 'coverage', report, 'drill-help'); node('p', 'evidenceRule', report, 'drill-help');
  node('p', 'noAnswers', report); const list = node('ul', 'evidence', report); list.id = 'drill-evidence';
  let words, snapshot, controller, timer, expiryTimer, receivedAt = 0, version = 0, acting = false, note = '', detail = '', context = '', reportKey = '';
  const operator = () => { try { return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || ''); } catch { return false; } };
  const say = (key, ...args) => (words?.[key] || key).replace(/\{(\d+)\}/g, (_, index) => index < args.length ? String(args[index]) : _);
  const set = (element, value) => { if (element.textContent !== String(value)) element.textContent = String(value); };
  const integer = value => Number.isSafeInteger(value) && value >= 0;
  const number = value => new Intl.NumberFormat(language === 'bn' ? 'bn-Latn' : 'en', {numberingSystem: 'latn'}).format(value);
  const busy = () => snapshot?.current && ['preparing', 'running', 'stopping'].includes(snapshot.current.state);
  function valid(value) {
    if (!value || value.scope !== 'internet_delivery' || typeof value.available !== 'boolean' || !['min_duration_seconds', 'max_duration_seconds', 'max_report_evidence'].every(key => integer(value[key]) && value[key] > 0) || value.min_duration_seconds > value.max_duration_seconds) return false;
    const job = value.current; if (job === undefined || job === null) return true;
    const observation = item => item && typeof item.target === 'string' && item.target && ['contact', 'lighthouse', 'internet_relay'].includes(item.source) && ['', 'lan', 'own_network', 'domestic', 'abroad'].includes(item.scope) && ['lan_stream', 'tcp_443', 'tcp', 'quic'].includes(item.transport) && typeof item.answered === 'boolean' && integer(item.at) && item.at <= 8640000000000;
    const frame = item => item && ['observed_at', 'valid_until'].every(key => integer(item[key])) && (item.observed_at === 0 ? item.state === '' : ['unknown', 'internet', 'country', 'isp', 'lan', 'off_grid', 'filtered'].includes(item.state)) && item.coverage && ['lan', 'contacts', 'lighthouses', 'internet'].every(key => typeof item.coverage[key] === 'boolean') && Array.isArray(item.evidence) && item.evidence.length <= value.max_report_evidence && item.evidence.every(observation);
    return job.scope === value.scope && /^[a-f0-9]{32}$/.test(job.id) && ['preparing', 'running', 'stopping', 'completed', 'canceled', 'failed'].includes(job.state) &&
      ['duration_seconds', 'remaining_seconds', 'started_at', 'expires_at', 'ended_at', 'internet_before'].every(key => integer(job[key])) && job.duration_seconds >= value.min_duration_seconds && job.duration_seconds <= value.max_duration_seconds && job.remaining_seconds <= job.duration_seconds &&
      frame(job.before) && frame(job.after) && (job.error === undefined || typeof job.error === 'string') && Array.isArray(job.answered) && job.answered.length <= value.max_report_evidence && job.answered.every(item => observation(item) && item.answered === true && item.at > job.started_at && item.at <= job.ended_at);
  }
  function render() {
    if (!words) return; root.hidden = false;
    for (const key of ['title', 'scope', 'settings', 'durationLabel', 'start', 'stop', 'continues', 'reportTitle', 'durationReportLabel', 'beforeLabel', 'afterLabel', 'connectionsLabel', 'evidenceRule', 'noAnswers']) set(nodes[key], say(key));
    for (const minutes of [1, 5, 10]) set(nodes['minutes' + minutes], say(minutes === 1 ? 'minute' : 'minutes', number(minutes)));
    const available = operator() && snapshot?.available;
    form.hidden = !available; duration.disabled = acting || !!busy(); start.disabled = acting || !!busy() || !available;
    for (const option of duration.options) option.disabled = !!snapshot && (Number(option.value) < snapshot.min_duration_seconds || Number(option.value) > snapshot.max_duration_seconds);
    if (duration.selectedOptions[0]?.disabled) duration.value = Array.from(duration.options).find(option => !option.disabled)?.value || '';
    stop.hidden = !operator() || !busy(); stop.disabled = acting || snapshot?.current?.state === 'stopping';
    root.setAttribute('aria-busy', String(acting));
    const job = snapshot?.current;
    const remaining = job ? Math.max(0, job.remaining_seconds - Math.floor((performance.now() - receivedAt) / 1000)) : 0;
    let message = !operator() ? say('operatorOnly') : !available ? say('unavailable') : !job ? say('ready') : ['preparing', 'running'].includes(job.state) && job.expires_at && !remaining ? say('checking') : say(job.state, number(remaining));
    if (note) message = say(note); set(state, message); set(nodes.detail, detail || (job?.state === 'failed' ? job.error || '' : ''));
    report.hidden = !operator() || !job || !['completed', 'canceled', 'failed'].includes(job.state) || !job.after.observed_at;
    if (report.hidden) { list.replaceChildren(); reportKey = ''; return; }
    set(nodes.durationReportValue, say('seconds', number(job.duration_seconds))); set(nodes.beforeValue, say('reach_' + job.before.state)); set(nodes.afterValue, say('reach_' + job.after.state)); set(nodes.connectionsValue, number(job.internet_before));
    const coverage = job.after.coverage;
    set(nodes.coverage, coverage.lan && !coverage.contacts && !coverage.lighthouses && !coverage.internet ? say('lanCoverage') : say('coverageLimited'));
    nodes.noAnswers.hidden = job.answered.length > 0;
    const key = language + ':' + job.id + ':' + JSON.stringify(job.answered);
    if (key !== reportKey) {
      reportKey = key; list.replaceChildren();
      for (const item of job.answered) {
        const row = document.createElement('li'), target = document.createElement('code'), at = document.createElement('span');
        target.textContent = item.target;
        at.textContent = ' — ' + say('answeredAt', new Date(item.at * 1000).toLocaleTimeString(language === 'bn' ? 'bn-Latn' : 'en', {hour: '2-digit', minute: '2-digit', second: '2-digit', numberingSystem: 'latn'}));
        row.append(target, at); list.append(row);
      }
    }
  }
  async function responseJSON(response) {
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
        const value = await responseJSON(await fetch(new URL(`i18n/drills/${locale}.json`, assetBase), {signal: owned.signal, credentials: 'omit', redirect: 'error'}));
        if (!value || !value.title || !Object.values(value).every(item => typeof item === 'string' && item)) throw new Error('unavailable');
        catalogs.set(locale, value);
      }
      if (current !== version) return; words = catalogs.get(locale);
      if (!operator()) { clearTimeout(expiryTimer); snapshot = null; note = ''; detail = ''; return; }
      const value = await responseJSON(await apiFetch(endpoint, {cache: 'no-store', signal: owned.signal}));
      if (!valid(value)) throw new Error(say('unavailable'));
      if (current !== version) return; snapshot = value; receivedAt = performance.now();
      clearTimeout(expiryTimer);
      if (busy() && value.current.remaining_seconds > 0) expiryTimer = setTimeout(render, value.current.remaining_seconds * 1000);
      if (note === 'unavailable') { note = ''; detail = ''; }
    } catch (error) { if (current === version) { clearTimeout(expiryTimer); snapshot = null; note = 'unavailable'; detail = !owned.signal.aborted && locale === language ? error.message : ''; } }
    finally { clearTimeout(timeout); if (current === version) { render(); if (operator() && activeArea === 'network' && !document.hidden) timer = setTimeout(refresh, 2000); } }
  }
  async function post(action, payload) {
    const status = await responseJSON(await apiFetch('/_beacon/api/status', {cache: 'no-store', signal: AbortSignal.timeout(5000)}));
    if (typeof status.csrf_token !== 'string' || !status.csrf_token) throw new Error(say('unavailable'));
    const response = await apiFetch(endpoint + '/' + action, {method: 'POST', cache: 'no-store', signal: AbortSignal.timeout(5000), headers: {'Content-Type': 'application/json', 'X-Beacon-CSRF': status.csrf_token}, body: JSON.stringify(payload)});
    const accepted = await responseJSON(response);
    if (response.status !== 202 || !/^[a-f0-9]{32}$/.test(accepted.id) || action === 'stop' && accepted.id !== payload.id) throw new Error(say('unavailable'));
  }
  async function act(action, payload) {
    const locale = language; acting = true; note = ''; detail = ''; render();
    try { await post(action, payload); await refresh(); }
    catch (error) { note = 'failed'; detail = locale === language ? error.message : ''; }
    finally { acting = false; render(); }
  }
  form.addEventListener('submit', event => {
    event.preventDefault(); if (acting || busy() || !snapshot?.available || !operator()) return;
    const seconds = Number(duration.value);
    if (!integer(seconds) || seconds < snapshot.min_duration_seconds || seconds > snapshot.max_duration_seconds) { note = 'chooseDuration'; detail = ''; render(); return; }
    act('start', {duration_seconds: seconds});
  });
  stop.addEventListener('click', () => { if (!acting && busy() && operator()) act('stop', {id: snapshot.current.id}); });
  const update = () => {
    const next = `${activeArea}:${language}:${document.hidden}:${operator()}`;
    if (next !== context) { clearTimeout(expiryTimer); context = next; detail = ''; note = ''; snapshot = null; refresh(); }
  };
  document.addEventListener('visibilitychange', update);
  window.beaconDrills = {refresh: update};
})();
