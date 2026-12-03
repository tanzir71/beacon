// Consume the launcher fragment before any requests or share/copy actions.
if (location.hash.startsWith('#operator=')) {
  const match = /^#operator=([a-f0-9]{64})$/i.exec(location.hash);
  try { if (match) sessionStorage.setItem('beacon.operator', match[1]); } catch {}
  history.replaceState(null, '', '#home');
}

function apiFetch(path, options = {}) {
  const target = new URL(path, location.href);
  const headers = new Headers(options.headers);
  headers.delete('X-Beacon-Operator');
  if (target.origin === location.origin && target.pathname.startsWith('/_beacon/api/')) {
    headers.set('Accept-Language', language === 'bn' ? 'bn-Latn' : 'en');
    try {
      const token = sessionStorage.getItem('beacon.operator');
      if (/^[a-f0-9]{64}$/i.test(token || '')) headers.set('X-Beacon-Operator', token);
    } catch {}
  }
  // A redirect must not forward the capability to another origin or a site asset.
  return fetch(target, { ...options, headers, redirect: 'error' });
}





function preference(key, value) {
  try {
    if (value === undefined) return localStorage.getItem(key);
    localStorage.setItem(key, value);
  } catch {}
  return null;
}

const assetBase = new URL('./', document.currentScript.src);
let language = document.documentElement.lang.startsWith('bn') ? 'bn' : 'en';
let catalog = JSON.parse(document.querySelector('#beacon-i18n').textContent);
const catalogs = new Map([[language, catalog]]);

let activeArea = 'home';

let lastStatus = null;

const areaNames = [ 'home', 'messages', 'people', 'sites', 'network', 'safety' ];

function text(key, ...args) {
  return (catalog[key] ?? key).replace(/\{(\d+)\}/g, (match, index) => index < args.length ? String(args[index]) : match);
}

function applyLanguage() {
  document.documentElement.lang = language === 'bn' ? 'bn-Latn' : 'en';
  document.querySelectorAll('[data-i18n]').forEach(node => {
    node.textContent = text(node.dataset.i18n);
  });
  for (const attribute of ['aria-label', 'placeholder', 'alt']) document.querySelectorAll(`[data-i18n-${attribute}]`).forEach(node => node.setAttribute(attribute, text(node.getAttribute(`data-i18n-${attribute}`))));
  document.querySelectorAll('a[href*="/_beacon/help/"]').forEach(link => { const url = new URL(link.href); url.searchParams.set('lang', language); link.href = url.pathname + url.search; });
  document.querySelector('#page-title').textContent = text(activeArea);
  updateThemeLabel();
}

function updateThemeLabel() {
  const theme = document.documentElement.dataset.beaconTheme;
  document.querySelector('#theme-toggle').textContent = text(theme === 'dark' ? 'themeDark' : theme === 'light' ? 'themeLight' : 'themeAuto');
}

const rememberedTheme = preference('beacon.theme');

if ([ 'auto', 'dark', 'light' ].includes(rememberedTheme)) document.documentElement.dataset.beaconTheme = rememberedTheme;

function switchArea(focus = false) {
  const requested = location.hash.slice(1);
  activeArea = areaNames.includes(requested) ? requested : 'home';
  setSharingOpen(false);
  setAddonsOpen(false);
  areaNames.forEach(name => {
    document.querySelector(`#area-${name}`).hidden = name !== activeArea;
  });
  document.querySelectorAll('#application-nav a').forEach(link => {
    if (link.hash === `#${activeArea}`) link.setAttribute('aria-current', 'page'); else link.removeAttribute('aria-current');
  });
  document.querySelector('#page-title').textContent = text(activeArea);
  if (focus) document.querySelector('#page-title').focus();
  render();
  if (activeArea === 'messages') renderMessages();
  pollDomain();
  renderNetworkPaths();
  renderContactControls();
  renderPeerSites();
  renderSafety();
}

window.addEventListener('hashchange', () => {
  if (location.hash !== '#main') switchArea(true);
});

document.querySelector('#theme-toggle').addEventListener('click', () => {
  const themes = [ 'auto', 'dark', 'light' ];
  const next = themes[(themes.indexOf(document.documentElement.dataset.beaconTheme) + 1) % themes.length];
  document.documentElement.dataset.beaconTheme = next;
  preference('beacon.theme', next);
  updateThemeLabel();
});

async function changeLanguage(next) {
  if (next !== 'en' && next !== 'bn') return;
  if (!catalogs.has(next)) {
    const response = await fetch(new URL(`i18n/${next}.json`, assetBase), { credentials: 'omit', redirect: 'error' });
    if (!response.ok) throw new Error(text('unavailable'));
    const loaded = await response.json();
    const keys = Object.keys(catalog);
    if (Object.keys(loaded).length !== keys.length || keys.some(key => typeof loaded[key] !== 'string' || !loaded[key])) throw new Error(text('unavailable'));
    catalogs.set(next, loaded);
  }
  language = next;
  catalog = catalogs.get(next);
  preference('beacon.lang', next);
  const address = new URL(location.href);
  address.searchParams.set('lang', next);
  history.replaceState(null, '', address.pathname + address.search + address.hash);
  applyLanguage();
  render();
  renderLocalFacts();
  renderNetworkPaths();
  renderContactControls();
  renderPeople();
  renderMessages();
  renderLocalHTTPS(lastStatus?.https);
  renderFunnelApps();
  if (!addonsPanel.hidden) refreshAddons().catch(() => {});
  if (!sharingPanel.hidden) refreshSharing().catch(() => {});
  // Refresh localized notices without waiting on the independent status owner.
  loadStatus().catch(() => {});
}

document.querySelector('#language-toggle').addEventListener('click', async event => {
  event.currentTarget.disabled = true;
  try { await changeLanguage(language === 'en' ? 'bn' : 'en'); }
  catch { document.querySelector('#port-warning p').textContent = text('unavailable'); document.querySelector('#port-warning').hidden = false; }
  finally { document.querySelector('#language-toggle').disabled = false; }
});

document.querySelectorAll('[data-add-folder]').forEach(button => button.addEventListener('click', () => {
  document.querySelector('#folder-state').textContent = '';
  document.querySelector('#folder-path').removeAttribute('aria-invalid');
  document.querySelector('#folder-dialog').showModal();
  document.querySelector('#folder-path').focus();
}));

document.querySelector('#site-register-form').addEventListener('submit', async event => {
  if (event.submitter?.value === 'close') return;
  event.preventDefault();
  const button = document.querySelector('#folder-register');
  const input = document.querySelector('#folder-path');
  if (button.disabled) return;
  button.disabled = input.readOnly = true;
  input.removeAttribute('aria-invalid');
  document.querySelector('#folder-state').textContent = text('loading');
  try {
    await postSharing('/_beacon/api/sites', { path: input.value.trim() });
    await loadApps();
    await loadStatus().catch(() => { csrfToken = ''; });
    document.querySelector('#folder-state').textContent = text('folderRegistered');
  } catch (error) {
    document.querySelector('#folder-state').textContent = error.message;
    input.setAttribute('aria-invalid', 'true');
  } finally {
    button.disabled = input.readOnly = false;
    if (document.querySelector('#folder-dialog').open) input.focus();
  }
});

document.querySelector('#folder-open').addEventListener('click', async event => {
  const button = event.currentTarget;
  button.disabled = true;
  try {
    await postSharing('/_beacon/api/open-folder', {});
    document.querySelector('#folder-state').textContent = text('folderOpened');
  } catch (error) {
    document.querySelector('#folder-state').textContent = error.message;
  } finally {
    button.disabled = false;
  }
});

function renderLocalFacts() {
  const target = document.querySelector('#local-network-facts');
  target.classList.toggle('network-address', !!lastStatus);
  if (!lastStatus) {
    target.textContent = text('unavailable');
    return;
  }
  const parts = [ `HTTP: ${lastStatus.ports?.http || text('unknown')}` ];
  if (lastStatus.network?.lan_ip) parts.push(`LAN: ${lastStatus.network.lan_ip}`);
  if (lastStatus.https?.enabled) parts.push(`HTTPS: ${lastStatus.https.port}`);
  target.textContent = parts.join(' · ');
}

function renderHomeSites() {
  const target = document.querySelector('#home-sites');
  const failed = appsState === 'failed';
  const localSites = apps.filter(item => !item.hidden);
  target.replaceChildren();
  target.setAttribute('aria-busy', String(appsState === 'loading'));
  if (appsState === 'loading') {
    target.textContent = text('loadingSites');
    return;
  }
  document.querySelector('#home-count').textContent = failed ? text('unavailable') : `${localSites.length} ${text(localSites.length === 1 ? 'site' : 'sitePlural')}`;
  if (failed || !localSites.length) {
    const message = document.createElement('p');
    message.textContent = text(failed ? 'sitesError' : 'noSites');
    target.append(message);
    return;
  }
  for (const item of localSites) {
    const row = document.createElement('article');
    row.className = 'home-site';
    const details = document.createElement('div');
    const name = document.createElement('h3');
    name.textContent = item.name || item.slug;
    const metadata = document.createElement('p');
    metadata.textContent = `${text('site')} · ${text([ 'local', 'lan', 'tailscale', 'public' ].includes(item.visibility) ? item.visibility : 'visibilityUnknown')}`;
    const state = document.createElement('span');
    state.className = 'site-state';
    state.textContent = text([ 'ready', 'running', 'stopped', 'starting', 'crashed', 'needs-runtime' ].includes(item.status) ? item.status : 'unknown');
    details.append(name, metadata, state);
    row.append(details);
    const url = item.prefers_own_port && item.urls?.own ? item.urls.own : item.urls?.path;
    if (url && [ 'ready', 'running', 'stopped' ].includes(item.status)) {
      const open = document.createElement('a');
      open.className = 'mini-button';
      open.href = url;
      open.textContent = text('open');
      open.setAttribute('aria-label', `${text('open')} ${item.name || item.slug}`);
      row.append(open);
    } else {
      const manage = document.createElement('a');
      manage.className = 'mini-button';
      manage.href = '#sites';
      manage.textContent = text('manageSites');
      row.append(manage);
    }
    target.append(row);
  }
}

const search = document.querySelector('#app-search');

const grid = document.querySelector('#app-grid');

const empty = document.querySelector('#empty-state');

const errorState = document.querySelector('#error-state');

const count = document.querySelector('#app-count');

const sharingToggle = document.querySelector('#sharing-toggle');

const sharingPanel = document.querySelector('#sharing-panel');

const sharingClose = document.querySelector('#sharing-close');

const addonsToggle = document.querySelector('#addons-toggle');

const addonsPanel = document.querySelector('#addons-panel');

const addonsClose = document.querySelector('#addons-close');

const addonsList = document.querySelector('#addons-list');

const sharingURLs = document.querySelector('#sharing-urls');

const localHTTPSState = document.querySelector('#local-https-state');

const localHTTPSToggle = document.querySelector('#local-https-toggle');

const localTrustToggle = document.querySelector('#local-trust-toggle');

const localRootDownload = document.querySelector('#local-root-download');

const qrDialog = document.querySelector('#qr-dialog');

const qrImage = document.querySelector('#qr-image');

const qrAddress = document.querySelector('#qr-address');

const qrCopy = document.querySelector('#qr-copy');

const funnelDialog = document.querySelector('#funnel-dialog');

const funnelSlug = document.querySelector('#funnel-slug');

const funnelConfirmation = document.querySelector('#funnel-confirmation');

const funnelConfirm = document.querySelector('#funnel-confirm');

const funnelState = document.querySelector('#funnel-state');

const warningNotice = document.querySelector('#port-warning');

const warningDiagnose = document.querySelector('#warning-diagnose');

const warningDismiss = document.querySelector('#warning-dismiss');

const updateNotice = document.querySelector('#update-notice');

const publicSharingWarning = document.querySelector('#public-sharing-warning');

const addressChangeWarning = document.querySelector('#address-change-warning');

const logDialog = document.querySelector('#log-dialog');

const logTitle = document.querySelector('#log-title');

const logState = document.querySelector('#log-state');

const logOutput = document.querySelector('#log-output');

const logRefresh = document.querySelector('#log-refresh');

const databaseDialog = document.querySelector('#database-dialog');

const databaseTitle = document.querySelector('#database-title');

const databaseState = document.querySelector('#database-state');

const databaseContent = document.querySelector('#database-content');

const openAppsFolder = document.querySelector('#open-apps-folder');

const rescanApps = document.querySelector('#rescan-apps');

const hiddenAppsToggle = document.querySelector('#hidden-apps-toggle');

const funnelApps = document.querySelector('#funnel-apps');

let apps = [];

let appsState = 'loading';

let visible = [];

let selected = 0;

let currentQRURL = '';

let currentLogApp = null;

let currentFunnelApp = null;

let csrfToken = '';

let activeFunnels = new Map;

let dismissedWarningText = '';

let showHidden = false;

let openActionsSlug = '';

let addonsRefreshTimer = 0;

let addonsWereBusy = false;











async function copyText(value, button) {
  try {
    await navigator.clipboard.writeText(value);
  } catch {
    const helper = document.createElement('textarea');
    helper.value = value;
    helper.setAttribute('readonly', '');
    helper.style.position = 'fixed';
    helper.style.opacity = '0';
    document.body.append(helper);
    helper.select();
    document.execCommand('copy');
    helper.remove();
  }
  if (button) {
    const original = button.textContent;
    button.textContent = text('uiCopied');
    window.setTimeout(() => {
      button.textContent = original;
    }, 1200);
  }
}



function actionButton(label, action) {
  const button = document.createElement('button');
  button.type = 'button';
  button.textContent = label;
  button.dataset.action = action;
  return button;
}

























async function postSharing(path, payload) {
  const status = await loadStatus();
  const token = status?.csrf_token;
  if (!token) throw new Error(text('uiRefreshTheDashboardAndTryAgain'));
  const response = await apiFetch(path, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-Beacon-CSRF': token
    },
    body: JSON.stringify(payload)
  });
  if (!response.ok) {
    const detail = (await response.text()).trim();
    throw new Error(detail || text('uiBeaconCouldNotChangeThisSettingTry'));
  }
  return response;
}















sharingToggle.addEventListener('click', () => setSharingOpen(sharingPanel.hidden));

sharingClose.addEventListener('click', () => setSharingOpen(false));

addonsToggle.addEventListener('click', () => setAddonsOpen(addonsPanel.hidden));

addonsClose.addEventListener('click', () => setAddonsOpen(false));

warningDiagnose.addEventListener('click', () => window.location.assign('/_beacon/api/status'));

warningDismiss.addEventListener('click', () => {
  dismissedWarningText = warningNotice.querySelector('p').textContent;
  warningNotice.hidden = true;
});

qrCopy.addEventListener('click', () => copyText(currentQRURL, qrCopy));

logRefresh.addEventListener('click', refreshLogs);

localHTTPSToggle.addEventListener('click', async () => {
  localHTTPSToggle.disabled = true;
  try {
    await postSharing('/_beacon/api/https', {
      enabled: localHTTPSToggle.dataset.enabled !== 'true'
    });
    await reloadSharingState();
  } catch (error) {
    localHTTPSState.textContent = error.message;
  } finally {
    localHTTPSToggle.disabled = false;
  }
});

localTrustToggle.addEventListener('click', async () => {
  const removingTrust = localTrustToggle.dataset.installed === 'true';
  if (removingTrust) {
    const confirmed = window.confirm(text('uiStoppingTrustMakesBrowsersOnThisComputer'));
    if (!confirmed) return;
  }
  localTrustToggle.disabled = true;
  try {
    await postSharing('/_beacon/api/trust', {
      installed: localTrustToggle.dataset.installed !== 'true'
    });
    await loadStatus();
  } catch (error) {
    localHTTPSState.textContent = error.message;
  } finally {
    localTrustToggle.disabled = false;
  }
});

funnelConfirmation.addEventListener('input', () => {
  funnelConfirm.disabled = !currentFunnelApp || funnelConfirmation.value !== currentFunnelApp.slug;
  funnelState.textContent = '';
});

funnelConfirm.addEventListener('click', async () => {
  if (!currentFunnelApp) return;
  funnelConfirm.disabled = true;
  funnelState.textContent = text('uiCreatingTheTemporaryPublicLink');
  await changeFunnel(currentFunnelApp, true, funnelConfirmation.value);
  if (funnelDialog.open) funnelConfirm.disabled = funnelConfirmation.value !== currentFunnelApp.slug;
});

funnelDialog.addEventListener('close', () => {
  currentFunnelApp = null;
});

document.addEventListener('click', event => {
  if (!event.target.closest('.app-card')) {
    document.querySelectorAll('.card-actions').forEach(menu => {
      menu.hidden = true;
    });
    document.querySelectorAll('.card-actions-toggle').forEach(button => {
      button.setAttribute('aria-expanded', 'false');
    });
    document.querySelectorAll('.app-card').forEach(card => {
      card.dataset.actionsOpen = 'false';
    });
    openActionsSlug = '';
  }
});

search.addEventListener('input', () => {
  selected = 0;
  render();
});

search.addEventListener('keydown', event => {
  if (!visible.length) return;
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault();
    selected = (selected + (event.key === 'ArrowDown' ? 1 : -1) + visible.length) % visible.length;
    render();
    grid.children[selected]?.scrollIntoView({
      block: 'nearest'
    });
  }
  if (event.key === 'Enter') {
    event.preventDefault();
    const link = grid.children[selected]?.querySelector('[data-app-link]');
    if (event.ctrlKey || event.metaKey) window.open(link?.href, '_blank', 'noopener'); else link?.click();
  }
});

document.addEventListener('keydown', event => {
  if (event.key === '/' && !event.ctrlKey && !event.metaKey && !event.altKey && !event.target.closest('input, textarea, [contenteditable], dialog')) {
    event.preventDefault();
    if (activeArea !== 'sites') {
      history.pushState(null, '', '#sites');
      switchArea();
    }
    search.focus();
  }
  if (event.key === 'Escape') {
    setSharingOpen(false);
    setAddonsOpen(false);
  }
});

function loadApps() {
  return apiFetch('/_beacon/api/apps?include_hidden=1').then(response => {
    if (!response.ok) throw new Error(text('uiBeaconCouldNotLoadYourAppsTry'));
    return response.json();
  }).then(items => {
    apps = items;
    appsState = 'ready';
    render();
    renderFunnelApps();
  }).catch(() => {
    appsState = 'failed';
    apps = [];
    visible = [];
    grid.replaceChildren();
    renderHomeSites();
    grid.setAttribute('aria-busy', 'false');
    count.textContent = text('unavailable');
    empty.hidden = true;
    errorState.hidden = false;
  });
}

hiddenAppsToggle.addEventListener('click', () => {
  showHidden = !showHidden;
  selected = 0;
  render();
});

openAppsFolder.addEventListener('click', async () => {
  try {
    await postSharing('/_beacon/api/open-folder', {});
  } catch (error) {
    warningNotice.querySelector('p').textContent = error.message;
    warningNotice.hidden = false;
  }
});

rescanApps.addEventListener('click', async () => {
  rescanApps.disabled = true;
  rescanApps.textContent = text('uiRescanning');
  try {
    await postSharing('/_beacon/api/rescan', {});
    await loadApps();
  } catch (error) {
    warningNotice.querySelector('p').textContent = error.message;
    warningNotice.hidden = false;
  } finally {
    rescanApps.disabled = false;
    rescanApps.textContent = text('uiRescanApps');
  }
});

let peopleSnapshot = null;

let peopleRenderKey = '';

let peopleFailed = false;

let peopleRequestedAt = 0;

let homeExpiryTimer = 0;

let homeRenderKey = '';

function homePeerAge(person) {
  const observed = peopleSnapshot?.observed_at;
  if (!person || !Number.isSafeInteger(observed) || observed <= 0 || !Number.isSafeInteger(person.last_seen) || person.last_seen <= 0 || person.last_seen > observed + 5) return Infinity;
  return Math.max(0, observed - person.last_seen) + (performance.now() - peopleRequestedAt) / 1000;
}

function isHomePeer(person) {
  return !!person && !peopleFailed && peopleSnapshot?.discovery_available === true && !person.legacy && person.reachable === true && person.transport === 'LAN' && /^[a-f0-9]{64}$/i.test(person.id) && person.id !== peopleSnapshot.identity?.public_key && typeof person.peer_id === 'string' && person.peer_id.length > 0 && homePeerAge(person) < 60;
}

function renderHomeNetwork() {
  window.clearTimeout(homeExpiryTimer);
  if (activeArea !== 'home') return;
  const target = document.querySelector('#home-network-peers');
  const ready = !peopleFailed && peopleSnapshot?.discovery_available === true;
  const peers = ready ? peopleSnapshot.people.filter(isHomePeer) : [];
  const expiring = ready ? peopleSnapshot.people.filter(person => isHomePeer(person) || person?.legacy && homePeerAge(person) < 60) : [];
  const legacy = expiring.some(person => person.legacy);
  const state = peopleFailed || (!peopleSnapshot ? 'loading' : !ready ? 'discoveryUnavailable' : peers.length ? 'peopleLoaded' : 'networkEmpty');
  const signature = JSON.stringify([language, state, peers, legacy]);
  if (signature !== homeRenderKey) {
    homeRenderKey = signature;
    const focused = target.contains(document.activeElement) ? document.activeElement.closest('[data-peer]')?.dataset.peer : null;
    document.querySelector('#home-network-state').textContent = text(state);
    document.querySelector('#home-peer-count').textContent = ready ? `${peers.length} ${text('people')}` : '';
    document.querySelector('#home-legacy').hidden = !legacy;
    target.setAttribute('aria-busy', String(!peopleSnapshot && !peopleFailed));
    target.replaceChildren(...peers.map(person => {
      const row = document.createElement('article');
      row.className = 'home-site home-peer';
      row.dataset.peer = person.id;
      const mark = document.createElement('span');
      mark.className = 'peer-mark';
      mark.setAttribute('aria-hidden', 'true');
      mark.textContent = String(person.name || person.id).trim().split(/\s+/).slice(0, 2).map(word => word[0]).join('').toUpperCase();
      const details = document.createElement('div');
      const name = document.createElement('h3');
      name.textContent = person.name || person.id;
      const evidence = document.createElement('p');
      evidence.textContent = `${text('lan')} · ${text('lastSeen')}: ${timestamp(person.last_seen)}`;
      details.append(name, evidence);
      const button = actionButton(text('messageContact'), 'home-message');
      button.className = 'mini-button';
      button.setAttribute('aria-label', `${text('messageContact')} ${person.name || person.id}`);
      button.addEventListener('click', () => {
        if (!isHomePeer(person)) { renderHomeNetwork(); return; }
        chooseConversation(person.id);
        location.hash = 'messages';
      });
      row.append(mark, details, button);
      return row;
    }));
    if (focused) [...target.children].find(row => row.dataset.peer === focused)?.querySelector('button').focus({preventScroll:true});
  }
  if (expiring.length && !document.hidden) homeExpiryTimer = window.setTimeout(renderHomeNetwork, Math.max(1, Math.min(...expiring.map(person => 60 - homePeerAge(person))) * 1000));
}

let selectedPeer = '';

let conversationFailed = false;

let sendingMessage = false;

let domainTimer = 0;

let domainController;

let domainVersion = 0;

const conversations = new Map;

const drafts = new Map;

const peerInput = document.querySelector('#message-peer');

const messageBody = document.querySelector('#message-body');

const messageList = document.querySelector('#message-list');

const sendState = document.querySelector('#send-state');

function timestamp(seconds) {
  const date = new Date(Number(seconds) * 1e3);
  return seconds > 0 && Number.isFinite(date.getTime()) ? date.toLocaleString(text('dateLocale'), { numberingSystem: 'latn' }) : text('unknown');
}

function renderPeople() {
  renderHomeNetwork();
  const signature = JSON.stringify([ language, peopleSnapshot?.people, peopleSnapshot?.identity, peopleFailed ]);
  if (signature === peopleRenderKey) return;
  peopleRenderKey = signature;
  document.querySelector('#people-state').textContent = text(peopleFailed || (!peopleSnapshot ? 'loading' : peopleSnapshot.people.length ? 'peopleLoaded' : 'peopleEmpty'));
  const identity = peopleSnapshot?.identity;
  document.querySelector('#own-identity').hidden = !identity?.public_key;
  document.querySelector('#identity-name').textContent = identity?.name || '';
  document.querySelector('#identity-key').textContent = identity?.public_key || '';
  document.querySelector('#identity-peer').textContent = identity?.peer_id || '';
  document.querySelector('#people-list').replaceChildren(...(peopleSnapshot?.people || []).map(person => {
    const row = document.createElement('article');
    row.className = 'person-row';
    const name = document.createElement('h2');
    name.textContent = person.name || person.id;
    const key = document.createElement('code');
    key.textContent = person.id;
    const evidence = document.createElement('p');
    evidence.textContent = [ peopleFailed || person.legacy ? text('unknown') : `${person.reachable ? '●' : '○'} ${text(person.reachable ? 'reachable' : 'notReachable')}`, person.legacy ? text('legacyPeer') : person.transport, `${text('lastSeen')}: ${timestamp(person.last_seen)}`, person.peer_id ].filter(Boolean).join(' · ');
    const button = actionButton(text('messageContact'), 'message-contact');
    button.className = 'mini-button';
    button.disabled = !!person.legacy;
    if (person.legacy) button.title = text('legacyPeer');
    button.addEventListener('click', () => {
      chooseConversation(person.id);
      location.hash = 'messages';
    });
    row.append(name, key, evidence, button);
    return row;
  }));
}

function chooseConversation(peer) {
	window.beaconSquares?.direct();
  if (selectedPeer) drafts.set(selectedPeer, messageBody.value);
  selectedPeer = peer.trim();
  peerInput.value = selectedPeer;
  messageBody.value = drafts.get(selectedPeer) || '';
  conversationFailed = false;
  sendState.textContent = '';
  renderMessages();
}



async function pollDomain() {
  window.clearTimeout(domainTimer);
  domainController?.abort();
  const version = ++domainVersion;
  window.clearTimeout(homeExpiryTimer);
  renderHomeNetwork();
  if (document.hidden || ![ 'home', 'people', 'messages' ].includes(activeArea) || activeArea === 'messages' && !selectedPeer) return;
  const area = activeArea;
  const peopleArea = area !== 'messages';
  const peer = selectedPeer;
  const controller = new AbortController;
  domainController = controller;
  const timeout = window.setTimeout(() => controller.abort(), 8e3);
  const requestedAt = performance.now();
  try {
    const path = peopleArea ? '/_beacon/api/people' : `/_beacon/api/messages?peer=${encodeURIComponent(peer)}`;
    const response = await apiFetch(path, {
      signal: controller.signal,
      cache: 'no-store'
    });
    if (!response.ok) throw new Error(response.status === 403 ? 'privateUnavailable' : 'unavailable');
    const data = await response.json();
    if (version !== domainVersion) return;
    if (peopleArea) {
      if (!data.available || !Array.isArray(data.people) || !data.people.every(person => person && typeof person.id === 'string') || typeof data.discovery_available !== 'boolean' || !Number.isSafeInteger(data.observed_at) || data.observed_at <= 0) throw new Error('unavailable');
      peopleSnapshot = data;
      peopleRequestedAt = requestedAt;
      peopleFailed = data.discovery_available ? false : 'discoveryUnavailable';
    } else {
      if (!Array.isArray(data.messages)) throw new Error('unavailable');
      conversations.set(peer, data.messages);
      conversationFailed = false;
    }
  } catch (error) {
    if (version !== domainVersion) return;
    if (peopleArea) peopleFailed = error.message === 'privateUnavailable' ? error.message : 'peopleFailed';
    else conversationFailed = error.message === 'privateUnavailable' ? error.message : 'messagesFailed';
  } finally {
    window.clearTimeout(timeout);
    if (version === domainVersion) {
      if (peopleArea) renderPeople(); else renderMessages();
      domainTimer = window.setTimeout(pollDomain, 2e3);
    }
  }
}

document.addEventListener('visibilitychange', pollDomain);

document.querySelector('#identity-copy').addEventListener('click', event => copyText(peopleSnapshot.identity.public_key, event.currentTarget));







if ('EventSource' in window) {
  const appEvents = new EventSource('/_beacon/api/events');
  appEvents.addEventListener('apps-changed', () => {
    loadApps();
    loadStatus().catch(() => {});
  });
}

async function loadStatus() {
  const response = await apiFetch('/_beacon/api/status');
  if (!response.ok) throw new Error(text('uiBeaconCouldNotLoadItsStatusTry'));
  if (response.headers.get('X-Beacon-Peer-Sites')) renderPeerSites(true);
  const status = await response.json();
  lastStatus = status;
  renderLocalFacts();
  csrfToken = status.csrf_token || csrfToken;
  activeFunnels = new Map((status.sharing?.public || []).map(entry => [ entry.slug, entry ]));
  renderFunnelApps();
  renderLocalHTTPS(status.https);
  if (apps.length) render();
  if (status.network?.change) {
    addressChangeWarning.querySelector('[data-old-lan-ip]').textContent = status.network.change.old_lan_ip;
    addressChangeWarning.querySelector('[data-new-lan-ip]').textContent = status.network.change.new_lan_ip;
    addressChangeWarning.hidden = false;
    const dismiss = addressChangeWarning.querySelector('button');
    if (!dismiss.dataset.bound) {
      dismiss.dataset.bound = 'true';
      dismiss.addEventListener('click', async () => {
        const dismissal = await apiFetch('/_beacon/api/network-change/dismiss', {
          method: 'POST',
          headers: {
            'X-Beacon-CSRF': csrfToken
          }
        });
        if (dismissal.ok) addressChangeWarning.hidden = true;
      });
    }
  }
  const publicWarnings = (status.warnings || []).filter(warning => warning.startsWith('public_sharing_active:'));
  const otherWarnings = (status.warnings || []).filter(warning => !warning.startsWith('public_sharing_active:'));
  publicSharingWarning.hidden = publicWarnings.length === 0;
  if (publicWarnings.length) {
    publicSharingWarning.querySelector('p').textContent = publicWarnings.map(warning => warning.replace('public_sharing_active:', text('uiPublicSharingIsActive'))).join(' ');
  }
  if (otherWarnings.length) {
    const warningText = otherWarnings.join(' ');
    warningNotice.querySelector('p').textContent = warningText;
    warningNotice.hidden = warningText === dismissedWarningText;
  } else {
    warningNotice.hidden = true;
    dismissedWarningText = '';
  }
  if (status.update?.available) {
    updateNotice.querySelector('p').textContent = text('uiBeacon0IsAvailableNothingIsDownloaded', status.update.version);
    updateNotice.querySelector('a').href = status.update.url;
    updateNotice.hidden = false;
  } else {
    updateNotice.hidden = true;
  }
  return status;
}

loadStatus().catch(() => {
  lastStatus = null;
  renderLocalFacts();
});



// Network controls and their catalog stay out of the initial Home response.
let networkLoading;
let safetyLoading;
function renderSafety(){if(activeArea!=='safety')return;if(window.beaconSafety)return window.beaconSafety.refresh();if(safetyLoading)return;safetyLoading=true;const script=document.createElement('script');script.src=new URL('safety.js',assetBase);script.onload=()=>window.beaconSafety?.refresh();script.onerror=()=>{safetyLoading=false;script.remove()};document.head.append(script)}
function renderNetworkPaths() {
  if (activeArea !== 'network' && !window.beaconNetwork) return;
  if (!networkLoading) networkLoading = new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = new URL('network.js', assetBase);
    script.onload = () => window.beaconNetwork ? resolve() : reject(new Error('unavailable'));
    script.onerror = () => { script.remove(); networkLoading = null; reject(new Error('unavailable')); };
    document.head.append(script);
  });
  networkLoading.then(() => window.beaconNetwork.refresh()).catch(() => {
    document.querySelector('#paths-state').textContent = text('unavailable');
    document.querySelector('#network-paths').setAttribute('aria-busy', 'false');
  });
}
document.addEventListener('visibilitychange', renderNetworkPaths);

let contactsLoading;
function renderContactControls() {
  if (activeArea !== 'people' && !window.beaconContacts) return;
  if (!contactsLoading) contactsLoading = new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = new URL('contacts.js', assetBase);
    script.onload = () => {
      document.querySelector('#contact-controls-error')?.remove();
      window.beaconContacts ? resolve() : reject(new Error('unavailable'));
    };
    script.onerror = () => { script.remove(); contactsLoading = null; reject(new Error('unavailable')); };
    document.head.append(script);
  });
  contactsLoading.then(() => window.beaconContacts.refresh()).catch(() => {
    let state = document.querySelector('#contact-controls-error');
    if (!state) {
      state = document.createElement('p');
      state.id = 'contact-controls-error';
      state.setAttribute('role', 'status');
      document.querySelector('#area-people').append(state);
    }
    state.textContent = text('unavailable');
  });
}
document.addEventListener('visibilitychange', renderContactControls);

// Chat is fetched only after entering Messages; all requests retain apiFetch.
let chatLoading;
function renderMessages() {
  if (activeArea !== 'messages' && !window.beaconChat) return;
  if (!chatLoading) chatLoading = new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = new URL('chat.js', assetBase);
    script.onload = () => window.beaconChat ? resolve() : reject(new Error('unavailable'));
    script.onerror = reject;
    document.head.append(script);
  });
  chatLoading.then(() => window.beaconChat.render()).catch(() => {
    document.querySelector('#conversation-state').textContent = text('messagesFailed');
  });
}


let hostingLoading;
function ensureSites() {
  if (!hostingLoading) hostingLoading = new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = new URL('sites.js', assetBase);
    script.onload = () => {
      if (!window.beaconSites) return reject(new Error('unavailable'));
      window.beaconSites.renderLocalHTTPS(lastStatus?.https);
      window.beaconSites.renderFunnelApps();
      window.beaconSites.refreshSharing().catch(() => { sharingURLs.textContent = text('uiNoVerifiedAddressIsAvailableYet'); });
      resolve();
    };
    script.onerror = reject;
    document.head.append(script);
  });
  return hostingLoading;
}
function render() {
  renderHomeSites();
  if (activeArea === 'sites') ensureSites().then(() => window.beaconSites.render()).catch(() => { grid.setAttribute('aria-busy', 'false'); errorState.hidden = false; });
}
function renderPeerSites(force) {
  if (activeArea === 'sites' || window.beaconPeerSites || force) ensureSites().then(()=>window.beaconSites.loadPeerSites()).catch(()=>{});
}
function setSharingOpen(open) {
  if (window.beaconSites) window.beaconSites.setSharingOpen(open);
  else if (open) ensureSites().then(() => window.beaconSites.setSharingOpen(true));
}
function setAddonsOpen(open) {
  if (window.beaconSites) window.beaconSites.setAddonsOpen(open);
  else if (open) ensureSites().then(() => window.beaconSites.setAddonsOpen(true));
}
function renderFunnelApps() { window.beaconSites?.renderFunnelApps(); }
function renderLocalHTTPS(status) { window.beaconSites?.renderLocalHTTPS(status); }
function refreshAddons() { return ensureSites().then(() => window.beaconSites.refreshAddons()); }
function refreshSharing() { return ensureSites().then(() => window.beaconSites.refreshSharing()); }
function refreshLogs() { return ensureSites().then(() => window.beaconSites.refreshLogs()); }
function reloadSharingState() { return ensureSites().then(() => window.beaconSites.reloadSharingState()); }
function changeFunnel(...args) { return ensureSites().then(() => window.beaconSites.changeFunnel(...args)); }
applyLanguage();
switchArea();
loadApps();
const requestedLanguage = new URL(location.href).searchParams.get('lang');
if (['en', 'bn'].includes(requestedLanguage)) preference('beacon.lang', requestedLanguage);
const preferredLanguage = ['en', 'bn'].includes(requestedLanguage) ? requestedLanguage : preference('beacon.lang');
if (preferredLanguage && preferredLanguage !== language) changeLanguage(preferredLanguage).catch(() => {});
