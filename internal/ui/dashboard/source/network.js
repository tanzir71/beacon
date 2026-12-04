// Lazy message-path controls. Transport facts come only from the live owner.
(() => {
	let seedsLoading;
	let bundlesLoading;
	let drillsLoading;
	let lighthouseLoading;
	function refreshLighthouse() {
		if (activeArea !== 'network' && !window.beaconLighthouse) return;
		if (!lighthouseLoading) lighthouseLoading = new Promise((resolve, reject) => {
			const script = document.createElement('script'); script.src = new URL('lighthouse.js', assetBase);
			script.onload = () => { document.querySelector('#lighthouse-load-error')?.remove(); window.beaconLighthouse ? resolve() : reject(new Error('unavailable')); };
			script.onerror = () => { script.remove(); lighthouseLoading = null; reject(new Error('unavailable')); };
			document.head.append(script);
		});
		lighthouseLoading.then(() => window.beaconLighthouse.refresh()).catch(() => {
			let state = document.querySelector('#lighthouse-load-error');
			if (!state) { state = document.createElement('p'); state.id = 'lighthouse-load-error'; state.setAttribute('role', 'status'); document.querySelector('#network-paths').append(state); }
			state.textContent = text('unavailable');
		});
	}
	function refreshDrills() {
		if (activeArea !== 'network' && !window.beaconDrills) return;
		if (!drillsLoading) drillsLoading = new Promise((resolve, reject) => {
			const script = document.createElement('script'); script.src = new URL('drills.js', assetBase);
			script.onload = () => { document.querySelector('#drills-load-error')?.remove(); window.beaconDrills ? resolve() : reject(new Error('unavailable')); };
			script.onerror = () => { script.remove(); drillsLoading = null; reject(new Error('unavailable')); };
			document.head.append(script);
		});
		drillsLoading.then(() => window.beaconDrills.refresh()).catch(() => {
			let state = document.querySelector('#drills-load-error');
			if (!state) { state = document.createElement('p'); state.id = 'drills-load-error'; state.setAttribute('role', 'status'); document.querySelector('#network-paths').append(state); }
			state.textContent = text('unavailable');
		});
	}
	function refreshBundles() {
		if (activeArea !== 'network' && !window.beaconBundles) return;
		if (!bundlesLoading) bundlesLoading = new Promise((resolve, reject) => {
			const script = document.createElement('script'); script.src = new URL('bundles.js', assetBase);
			script.onload = () => { document.querySelector('#bundles-load-error')?.remove(); window.beaconBundles ? resolve() : reject(new Error('unavailable')); };
			script.onerror = () => { script.remove(); bundlesLoading = null; reject(new Error('unavailable')); };
			document.head.append(script);
		});
		bundlesLoading.then(() => window.beaconBundles.refresh()).catch(() => {
			let state = document.querySelector('#bundles-load-error');
			if (!state) { state = document.createElement('p'); state.id = 'bundles-load-error'; state.setAttribute('role', 'status'); document.querySelector('#network-paths').append(state); }
			state.textContent = text('unavailable');
		});
	}
	function refreshSeeds() {
		if (activeArea !== 'network' && !window.beaconSeeds) return;
		if (!seedsLoading) seedsLoading = new Promise((resolve, reject) => {
			const script = document.createElement('script'); script.src = new URL('seeds.js', assetBase);
			script.onload = () => { document.querySelector('#seeds-load-error')?.remove(); window.beaconSeeds ? resolve() : reject(new Error('unavailable')); };
			script.onerror = () => { script.remove(); seedsLoading = null; reject(new Error('unavailable')); };
			document.head.append(script);
		});
		seedsLoading.then(() => window.beaconSeeds.refresh()).catch(() => {
			let state = document.querySelector('#seeds-load-error');
			if (!state) { state = document.createElement('p'); state.id = 'seeds-load-error'; state.setAttribute('role', 'status'); document.querySelector('#network-paths').append(state); }
			state.textContent = text('unavailable');
		});
	}
  const area = document.querySelector('#network-paths');
  const state = document.querySelector('#paths-state');
  const body = document.querySelector('#paths-body');
  const translations = new Map();
  let words, snapshot, controller, timer, version = 0, saving = false, dirty = false, pending = '', savedAt = 0;
  const nodes = {};
  const pText = (key, ...args) => (words?.[key] || key).replace(/\{(\d+)\}/g, (match, index) => index < args.length ? String(args[index]) : match);
  function node(tag, name, parent, className) {
    const item = document.createElement(tag);
    if (tag === 'summary') {
      item.style.minHeight = '44px';
      item.style.paddingBlock = '10px';
    }
    if (className) item.className = className;
    nodes[name] = item;
    parent.append(item);
    return item;
  }
  const reachArea = document.createElement('section');
  reachArea.id = 'network-reach';
  reachArea.className = 'surface';
  reachArea.setAttribute('aria-labelledby', 'reach-title');
  reachArea.hidden = true;
  area.before(reachArea);
  node('h2', 'reachTitle', reachArea).id = 'reach-title';
  const reachStatus = node('p', 'reachStatus', reachArea, 'reach-signal');
  reachStatus.id = 'reach-state';
  reachStatus.setAttribute('aria-live', 'polite');
  node('span', 'reachMarker', reachStatus, 'reach-marker');
  node('span', 'reachLabel', reachStatus);
  node('p', 'reachExplanation', reachArea);
  node('p', 'reachCoverage', reachArea);
  node('p', 'reachAnswers', reachArea);
  const evidence = node('details', 'reachDetails', reachArea);
  node('summary', 'reachSummary', evidence);
  node('ul', 'reachList', evidence).id = 'reach-evidence';
  let reachData = null, reachFailed = false, reachReceivedAt = 0, reachExpiry = 0;
  function renderReach() {
    clearTimeout(reachExpiry);
    reachArea.hidden = !words;
    if (!words) return;
    const remaining = reachData ? (reachData.valid_until - reachData.observed_at) * 1000 - (performance.now() - reachReceivedAt) : 0;
    const current = reachData && remaining > 0 && !reachFailed;
    const state = current ? reachData.state : 'unknown';
    nodes.reachTitle.textContent = pText('reachTitle');
    nodes.reachMarker.textContent = state === 'filtered' ? '◐ ' : ['unknown', 'off_grid'].includes(state) ? '○ ' : '● ';
    nodes.reachMarker.classList.toggle('confirmed', !['unknown', 'off_grid'].includes(state));
    nodes.reachLabel.textContent = pText('reach_' + state);
    nodes.reachExplanation.textContent = reachFailed ? pText('reachUnavailable') : pText('reachExplanation');
    const coverage = current ? reachData.coverage : null;
    nodes.reachCoverage.textContent = reachFailed ? '' : reachData && !current ? pText('reachExpired') : coverage?.lan && !coverage.contacts && !coverage.lighthouses && !coverage.internet ? pText('reachLANOnly') : coverage && !Object.values(coverage).some(Boolean) ? pText('reachStopped') : state === 'unknown' && current ? pText('reachUnclassified') : '';
    nodes.reachAnswers.textContent = current ? pText('reachAnswers', reachData.evidence.filter(item => item.answered).length) : '';
    nodes.reachSummary.textContent = pText('reachEvidence');
    evidence.hidden = !current || !reachData.evidence.length;
    nodes.reachList.replaceChildren(...(current ? reachData.evidence : []).map(item => {
      const row = document.createElement('li');
      const label = document.createElement('span');
      label.textContent = `${pText('reach_' + item.source)} · ${pText('reach_' + item.transport)} · ${pText(item.answered ? 'reachAnswer' : 'reachFailed')}: `;
      const target = document.createElement('code');
      target.textContent = item.target;
      row.append(label, target);
      return row;
    }));
    if (current && activeArea === 'network' && !document.hidden) reachExpiry = setTimeout(renderReach, Math.max(1, remaining));
  }
  async function loadReach(current, owned) {
    const requestedAt = performance.now();
    try {
      const response = await apiFetch('/_beacon/api/network/reach', { signal: owned.signal, cache: 'no-store' });
      if (!response.ok) throw new Error('unavailable');
      const data = await response.json();
      if (!['unknown', 'internet', 'country', 'isp', 'lan', 'off_grid', 'filtered'].includes(data.state) || !Number.isSafeInteger(data.observed_at) || !Number.isSafeInteger(data.valid_until) || data.valid_until < data.observed_at || !data.coverage || !['lan', 'contacts', 'lighthouses', 'internet'].every(key => typeof data.coverage[key] === 'boolean') || !Array.isArray(data.evidence) || !data.evidence.every(item => item && typeof item.target === 'string' && ['contact', 'lighthouse', 'internet_relay'].includes(item.source) && ['lan_stream', 'tcp_443', 'tcp', 'quic', 'circuit'].includes(item.transport) && typeof item.answered === 'boolean' && Number.isSafeInteger(item.at))) throw new Error('unavailable');
      if (current !== version) return;
      reachData = data;
      reachReceivedAt = requestedAt;
      reachFailed = false;
    } catch {
      if (current !== version) return;
      reachData = null;
      reachFailed = true;
    }
  }
  node('p', 'intro', body);
  const form = node('form', 'form', body);
  const label = node('label', 'label', form);
  label.htmlFor = 'delivery-mode';
  const select = node('select', 'select', form);
  select.id = 'delivery-mode';
  select.setAttribute('aria-describedby', 'delivery-help delivery-active');
  for (const mode of ['automatic', 'internet', 'beacon']) {
    const option = node('option', mode, select);
    option.value = mode;
  }
  node('p', 'help', form).id = 'delivery-help';
  node('p', 'active', form).id = 'delivery-active';
  const save = node('button', 'save', form, 'primary-button');
  save.type = 'submit';
  const note = node('p', 'note', body);
  const facts = node('div', 'facts', body);
  for (const family of ['lan', 'internetPath']) {
    const section = node('section', family + 'Section', facts);
    node('h3', family + 'Title', section);
    node('p', family + 'State', section);
  }
  node('p', 'internetWarning', body);
  node('p', 'queue', body);
  node('p', 'limits', body);
  const dialing = node('details', 'dialing', body);
  node('summary', 'dialTitle', dialing);
  node('p', 'dialLimits', dialing);
  node('p', 'dialRetries', dialing);
  node('p', 'dialCounts', dialing).id = 'dial-state';
  node('p', 'seedDialCounts', dialing);
  node('p', 'transferCounts', dialing).id = 'network-transfer-counts';
  node('p', 'transferLimits', dialing);
  node('p', 'siteTransferLimits', dialing);
  node('p', 'fileTransferLimits', dialing);
  node('p', 'relayTransferLimits', dialing);
  const records = node('details', 'records', body);
  node('summary', 'recordsTitle', records);
  node('p', 'recordState', records).id = 'record-state';
  node('p', 'recordExchangeCounts', records);
  node('p', 'recordExchangeLimits', records);
  node('p', 'recordExchangeFrame', records);

  function validRecords(data) {
    return data && typeof data.available === 'boolean' && data.limits &&
      ['issued_at', 'expires_at', 'completed', 'imported', 'refused'].every(key => Number.isSafeInteger(data[key]) && data[key] >= 0) &&
      ['requests_per_peer', 'requests_global', 'bytes_per_peer', 'bytes_global', 'records_per_peer', 'records_global', 'records_per_frame', 'frame_bytes', 'window_seconds', 'publish_seconds', 'address_check_seconds'].every(key => Number.isSafeInteger(data.limits[key]) && data.limits[key] > 0) &&
      (!data.available || data.issued_at > 0 && data.expires_at > data.issued_at);
  }

  function validDialing(data) {
    return data && typeof data.available === 'boolean' && data.limits && data.counts &&
      ['connections', 'streams', 'requests', 'peers', 'addresses', 'lan_attempts_per_second', 'retry_jitter_percent'].every(key => Number.isSafeInteger(data.limits[key]) && data.limits[key] > 0) &&
      Array.isArray(data.limits.retry_seconds) && data.limits.retry_seconds.length === 4 && data.limits.retry_seconds.every(value => Number.isSafeInteger(value) && value > 0) &&
      ['signed_record', 'lan_discovery', 'explicit', 'unintroduced_refused'].every(key => Number.isSafeInteger(data.counts[key]) && data.counts[key] >= 0);
  }

  function validTransfers(data) {
    const traffic = data?.traffic, limits = data?.resource_limits, sites = data?.site_limits, files = data?.file_limits, relays = data?.relay_limits;
    return traffic && limits && sites && files && relays && ['PayloadBytes', 'PendingBytes', 'ActivePayloadBytes', 'ActivePendingBytes', 'ActiveTransfers', 'RuntimeTransfers', 'SiteTransfers', 'FileTransfers', 'RelayTransfers'].every(key => Number.isSafeInteger(traffic[key]) && traffic[key] >= 0) && Number.isSafeInteger(traffic.LimitBytes) && traffic.LimitBytes > 0 &&
      ['body_bytes', 'overhead_bytes', 'lifetime_millis', 'active_transfers', 'redirects'].every(key => Number.isSafeInteger(limits[key]) && limits[key] > 0) &&
      ['wire_bytes', 'active_owners', 'response_bytes', 'tunnel_bytes', 'lifetime_millis'].every(key => Number.isSafeInteger(sites[key]) && sites[key] > 0) &&
      ['response_bytes', 'overhead_bytes', 'lifetime_millis', 'active_owners'].every(key => Number.isSafeInteger(files[key]) && files[key] > 0) &&
      ['bytes_per_direction', 'lifetime_millis', 'overhead_bytes', 'active_owners'].every(key => Number.isSafeInteger(relays[key]) && relays[key] > 0) && files.active_owners === sites.active_owners && relays.active_owners === sites.active_owners && traffic.RuntimeTransfers <= limits.active_transfers && traffic.SiteTransfers + traffic.FileTransfers + traffic.RelayTransfers <= sites.active_owners && traffic.ActiveTransfers === traffic.RuntimeTransfers + traffic.SiteTransfers + traffic.FileTransfers + traffic.RelayTransfers;
  }

  function operator() {
    try { return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || ''); }
    catch { return false; }
  }
  function describe(path) {
    if (!path.supported) return pText('notSupported');
    if (!path.allowed) return pText('blocked');
    return !path.running ? pText('stopped') : path.connections ? pText('connected', path.connections) : pText('waiting');
  }
  body.hidden = true;
  function render() {
    renderReach();
    body.hidden = !words;
    if (!words) return;
    if (words) document.querySelector('#paths-title').textContent = pText('title');
    nodes.intro.textContent = pText('intro');
    nodes.label.textContent = pText('modeLabel');
    for (const mode of ['automatic', 'internet', 'beacon']) nodes[mode].textContent = pText(mode);
    if (snapshot && !dirty && !pending && !saving) select.value = snapshot.policy.mode;
    nodes.help.textContent = pText(select.value + 'Help');
    nodes.active.textContent = snapshot ? pText('active', pText(snapshot.policy.mode)) : '';
    nodes.save.textContent = pText(saving ? 'saving' : 'save');
    nodes.select.disabled = !snapshot || snapshot.policy.cautious || !operator() || saving;
    nodes.save.disabled = nodes.select.disabled || !dirty;
    note.textContent = !operator() ? pText('operatorOnly') : snapshot?.policy.cautious ? pText('cautious') : snapshot?.policy.mailbox_only ? pText('mailboxOnly') : '';
    facts.hidden = !snapshot;
    for (const family of ['lan', 'internetPath']) nodes[family + 'Title'].textContent = pText(family);
    if (snapshot) {
      nodes.lanState.textContent = describe(snapshot.lan);
      nodes.internetPathState.textContent = describe(snapshot.internet);
    }
    nodes.internetWarning.textContent = snapshot && !snapshot.internet.supported ? pText('internetUnavailable') : '';
    nodes.queue.textContent = pText('queue');
    nodes.limits.textContent = pText('limits');
    nodes.dialTitle.textContent = pText('dialTitle');
    const dial = snapshot?.dialing;
    const present = validDialing(dial);
    nodes.dialLimits.textContent = present ? pText('dialLimits', dial.limits.lan_attempts_per_second, dial.limits.connections, dial.limits.streams, dial.limits.requests, dial.limits.peers, dial.limits.addresses) : '';
    nodes.dialRetries.textContent = present ? pText('dialRetries', ...dial.limits.retry_seconds, dial.limits.retry_jitter_percent) : '';
    nodes.dialCounts.textContent = present && dial.available ? pText('dialCounts', dial.counts.signed_record, dial.counts.lan_discovery, dial.counts.explicit, dial.counts.unintroduced_refused) : pText('dialUnavailable');
    nodes.seedDialCounts.textContent = present && dial.available && Number.isSafeInteger(dial.counts.approved_seed) ? pText('seedDialCounts', dial.counts.approved_seed) : '';
    const transfers = validTransfers(snapshot);
    nodes.transferCounts.hidden = nodes.transferLimits.hidden = nodes.siteTransferLimits.hidden = nodes.fileTransferLimits.hidden = nodes.relayTransferLimits.hidden = !transfers;
    nodes.transferCounts.textContent = transfers ? pText('transferCounts', snapshot.traffic.ActiveTransfers, snapshot.traffic.ActivePayloadBytes, snapshot.traffic.ActivePendingBytes, snapshot.traffic.PayloadBytes, snapshot.traffic.LimitBytes) : '';
    nodes.transferLimits.textContent = transfers ? pText('transferLimits', snapshot.resource_limits.active_transfers, snapshot.resource_limits.body_bytes / 1048576, snapshot.resource_limits.redirects, snapshot.resource_limits.lifetime_millis / 60000) : '';
    nodes.siteTransferLimits.textContent = transfers ? pText('siteTransferLimits', snapshot.site_limits.response_bytes / 1048576, snapshot.site_limits.tunnel_bytes / 1048576, snapshot.site_limits.lifetime_millis / 60000) : '';
    nodes.fileTransferLimits.textContent = transfers ? pText('fileTransferLimits', snapshot.file_limits.response_bytes / 1024, snapshot.file_limits.lifetime_millis / 1000) : '';
    nodes.relayTransferLimits.textContent = transfers ? pText('relayTransferLimits', snapshot.relay_limits.bytes_per_direction / 1048576, snapshot.relay_limits.lifetime_millis / 60000) : '';
    nodes.recordsTitle.textContent = pText('recordsTitle');
    const record = dial?.records;
    const current = validRecords(record);
    nodes.recordState.textContent = current && record.available ? pText('recordPublished', timestamp(record.issued_at), timestamp(record.expires_at)) : pText('recordUnavailable');
    nodes.recordExchangeCounts.textContent = current ? pText('recordExchangeCounts', record.completed, record.imported, record.refused) : '';
    nodes.recordExchangeLimits.textContent = current ? pText('recordExchangeLimits', record.limits.window_seconds, record.limits.requests_per_peer, record.limits.requests_global, record.limits.bytes_per_peer / 1024, record.limits.records_per_peer, record.limits.bytes_global / 1024, record.limits.records_global) : '';
    nodes.recordExchangeFrame.textContent = current ? pText('recordExchangeFrame', record.limits.records_per_frame, record.limits.frame_bytes / 1024, record.limits.publish_seconds / 3600) : '';
  }
  select.addEventListener('change', () => { dirty = true; render(); });
  form.addEventListener('submit', async event => {
    event.preventDefault();
    if (!snapshot || saving || save.disabled) return;
    const mode = select.value;
    saving = true;
    state.textContent = pText('saving');
    render();
    try {
      // Configuration publication can rotate the CSRF token. Read the current
      // owner immediately before saving rather than using an old status poll.
      const statusResponse = await apiFetch('/_beacon/api/status', { cache: 'no-store', signal: AbortSignal.timeout(8000) });
      if (!statusResponse.ok) throw new Error(pText('changeUnavailable'));
      const status = await statusResponse.json();
      if (typeof status.csrf_token !== 'string' || !status.csrf_token) throw new Error(pText('changeUnavailable'));
      const response = await apiFetch('/_beacon/api/network/paths', {
        method: 'POST', signal: AbortSignal.timeout(8000), headers: { 'Content-Type': 'application/json', 'X-Beacon-CSRF': status.csrf_token },
        body: JSON.stringify({ mode }),
      });
      if (!response.ok) throw new Error(await response.text());
      pending = mode;
      savedAt = performance.now();
      dirty = false;
      state.textContent = pText('saved');
    } catch (error) { state.textContent = error.message; }
    finally { saving = false; render(); refresh(); }
  });
  function validPath(path) {
    return path && ['supported', 'allowed', 'running'].every(key => typeof path[key] === 'boolean') && Number.isSafeInteger(path.connections) && path.connections >= 0;
  }
  async function refresh() {
	refreshSeeds();
	refreshBundles();
	refreshDrills();
	refreshLighthouse();
    clearTimeout(timer);
    controller?.abort();
    const current = ++version;
    renderReach();
    if (document.hidden || activeArea !== 'network') return;
    controller = new AbortController();
    const owned = controller;
    const locale = language;
    const timeout = setTimeout(() => owned.abort(), 8000);
    let reachPromise;
    area.setAttribute('aria-busy', 'true');
    try {
      if (!translations.has(locale)) {
        const response = await fetch(new URL(`i18n/paths/${locale}.json`, assetBase), { signal: owned.signal, credentials: 'omit', redirect: 'error' });
        if (!response.ok) throw new Error('unavailable');
        const catalog = await response.json();
        if (!catalog || !Object.values(catalog).every(value => typeof value === 'string' && value)) throw new Error('unavailable');
        translations.set(locale, catalog);
      }
      if (current !== version) return;
      words = translations.get(locale);
      reachPromise = loadReach(current, owned);
      const response = await apiFetch('/_beacon/api/network/paths', { signal: owned.signal, cache: 'no-store' });
      if (!response.ok) throw new Error('unavailable');
      const data = await response.json();
      if (!data.policy || !['automatic', 'internet', 'beacon'].includes(data.policy.mode) || typeof data.policy.cautious !== 'boolean' || typeof data.policy.mailbox_only !== 'boolean' || !validPath(data.lan) || !validPath(data.internet)) throw new Error('unavailable');
      if (current !== version) return;
      snapshot = data;
      if (pending && data.saved_mode && data.saved_mode !== pending) { pending = ''; state.textContent = pText('superseded'); }
      else if (pending && data.policy.mode === pending) { pending = ''; state.textContent = pText('applied'); }
      else if (pending) state.textContent = pText(performance.now() - savedAt > 10000 ? 'pending' : 'saved');
      else if (state.dataset.failed || state.textContent === text('loading')) state.textContent = '';
      delete state.dataset.failed;
    } catch {
      if (current !== version) return;
      snapshot = null;
      state.dataset.failed = 'true';
      state.textContent = words ? pText('unavailable') : text('unavailable');
    } finally {
      if (reachPromise) await reachPromise;
      clearTimeout(timeout);
      if (current === version) {
        render();
        area.setAttribute('aria-busy', 'false');
        if (!document.hidden && activeArea === 'network') timer = setTimeout(refresh, 2000);
      }
    }
  }
  window.beaconNetwork = { refresh };
})();
