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
    try {
      const token = sessionStorage.getItem('beacon.operator');
      if (/^[a-f0-9]{64}$/i.test(token || '')) headers.set('X-Beacon-Operator', token);
    } catch {}
  }
  // A redirect must not forward the capability to another origin or a site asset.
  return fetch(target, { ...options, headers, redirect: 'error' });
}

const EN = {
  home: 'Reachable now',
  messages: 'Messages',
  people: 'People',
  sites: 'Sites',
  network: 'Network',
  safety: 'Safety',
  development: 'Development build · U1',
  status: 'Local status',
  theme: 'Theme: system',
  themeAuto: 'Theme: system',
  themeDark: 'Theme: night',
  themeLight: 'Theme: day',
  computer: 'On this computer',
  thisNetwork: 'On this network',
  networkEmpty: 'No authenticated LAN peers confirmed in the last minute.',
  discoveryUnavailable: 'Network discovery is off or unavailable.',
  loadingSites: 'Loading local sites...',
  addFolder: 'Add a folder',
  manageSites: 'Manage sites',
  reachUnknown: 'Reach is not measured',
  reachExplanation: 'No reach measurement here. Open People for discovery facts; local sites work independently.',
  notAvailable: 'Not available yet',
  beyond: 'Other networks',
  beyondExplanation: 'Remote sites and other networks are not available yet.',
  viewNetwork: 'View network development status',
  sitesIntro: 'Your local sites and their hosting controls.',
  noSites: 'No local sites added',
  folderInstructions: 'Register only a folder you own or may host. Files are read in place, without uploading or modifying them.',
  folderLimit: 'Paste the absolute path of an existing folder on this computer. Local access is required.',
  folderPath: 'Absolute path of an existing folder', registerFolder: 'Register folder', folderRegistered: 'Folder registered. See Home or Sites for the current list.',
  optional: 'Optional',
  openFolder: 'Open configured sites folder',
  folderOpened: 'Folder opened on this computer.',
  sitesError: 'The local site list could not be loaded. This does not tell us whether any individual site is running.',
  networkUnavailable: 'Delivery-path overview is not implemented',
  networkExplanation: 'No reach measurement here. Messages show stored delivery state and path only. Lighthouse and traffic-budget reporting are unavailable.',
  localFacts: 'Local hosting facts',
  statusLoading: 'Loading local status...',
  localFactsExplanation: 'A local address does not prove internet access or a connection to another Beacon.',
  hostingSettings: 'Site sharing and HTTPS settings',
  safetyUnavailable: 'Messaging safety tools are not implemented',
  safetyExplanation: 'Key backup, cautious delivery, safety-number verification and panic wipe are unavailable. Do not rely on this build for private messaging.',
  hostingSafety: 'Local hosting safety',
  hostingSafetyExplanation: 'Visibility, public-link confirmations and certificate trust controls are under Sites. Wider sharing requires explicit action. Beacon never changes site files.',
  site: 'site',
  sitePlural: 'sites',
  open: 'Open',
  ready: 'Ready to open',
  running: 'Running',
  stopped: 'Stopped · opens on request',
  starting: 'Starting',
  crashed: 'Stopped after repeated failures',
  'needs-runtime': 'Runtime required',
  unknown: 'Status unavailable',
  local: 'Only this computer',
  lan: 'Local network',
  tailscale: 'Tailscale',
  public: 'Public',
  visibilityUnknown: 'Visibility not reported',
  unavailable: 'Unavailable',
  privateUnavailable: 'Private access unavailable. Use the OS launcher or CLI. Showing the last loaded snapshot.',
  noMatches: 'No sites match your search.',
  recipient: 'Recipient public key',
  loadConversation: 'Open conversation',
  chooseConversation: 'Choose someone in People or enter a public key. Opening checks service availability.',
  writeMessage: 'Write a message',
  messageLimit: 'Maximum 32 KiB. Queued does not mean delivered.',
  sendMessage: 'Send message',
  yourIdentity: 'Your identity',
  copyFingerprint: 'Copy public fingerprint',
  peopleEmpty: 'Current discovery snapshot has no people.',
  peopleLoaded: 'Names are not verified identities.',
  peopleFailed: 'People unavailable. Previous entries do not prove current reach.',
  messagesFailed: 'Messaging is not implemented or unavailable. No messages can be sent or received without it. Below is the last loaded snapshot.',
  noMessages: 'No stored messages in this conversation.',
  reachable: 'Reachable',
  notReachable: 'Not currently reachable',
  lastSeen: 'Last seen',
  messageContact: 'Message',
  legacyPeer: 'Legacy Beacon · unsigned announcement; messaging unavailable',
  queued: 'Queued',
  delivered: 'Delivered',
  failed: 'Failed',
  sending: 'Saving message...',
  messageAccepted: 'Message stored. Its delivery state is shown below.',
  sendFailed: 'Acceptance not confirmed. Draft unchanged; check the conversation before retrying.',
  loading: 'Loading...',
  from: 'From',
  at: 'At'
};

const BN = {
  home: 'Ekhon ja pawa jay',
  messages: 'Message',
  people: 'Manush',
  sites: 'Site',
  network: 'Network',
  safety: 'Nirapotta',
  development: 'Development build · U1',
  status: 'Local obostha',
  theme: 'Theme: system',
  themeAuto: 'Theme: system',
  themeDark: 'Theme: raat',
  themeLight: 'Theme: din',
  computer: 'Ei computer-e',
  thisNetwork: 'Ei network-e',
  networkEmpty: 'Shesh ek minute-e jachai kora LAN peer nei.',
  discoveryUnavailable: 'Network-e khoja bondho ba ekhon kaj korche na.',
  loadingSites: 'Local site load hocche...',
  addFolder: 'Folder jog korun',
  manageSites: 'Site manage korun',
  reachUnknown: 'Reach mapa hocche na',
  reachExplanation: 'Ekhane reach mapa hoy na. Discovery People-e dekhun. Local site alada kaj kore.',
  notAvailable: 'Ekhono pawa jay na',
  beyond: 'Onno network',
  beyondExplanation: 'Remote site ar onno network ekhono pawa jay na.',
  viewNetwork: 'Network-er development obostha dekhun',
  sitesIntro: 'Apnar local site ebong hosting control.',
  noSites: 'Kono local site jog kora hoyni',
  folderInstructions: 'Nijer ba onumoti ache emon folder register korun. File eki jaygay pore; upload ba bodlay na.',
  folderLimit: 'Ei computer-er bidyoman folder-er puro path din. Register korte ei computer thekei khulte hobe.',
  folderPath: 'Bidyoman folder-er puro path', registerFolder: 'Folder register korun', folderRegistered: 'Folder register hoyeche. Talika Home ba Sites-e dekhun.',
  optional: 'Chaile',
  openFolder: 'Nirdharito site folder khulun',
  folderOpened: 'Ei computer-e nirdharito folder khola hoyeche.',
  sitesError: 'Local site-er talika load hoyni. Eta diye kono site cholche kina bojha jay na.',
  networkUnavailable: 'Delivery poth-er overview ekhono toiri hoyni',
  networkExplanation: 'Ekhane reach mapa hoy na. Message-e shudhu joma thaka delivery obostha ar poth dekhay. Lighthouse ar traffic budget-er hisab nei.',
  localFacts: 'Local hosting-er tothyo',
  statusLoading: 'Local obostha load hocche...',
  localFactsExplanation: 'Local address internet ba onno Beacon-er shathe jogajog-er proman noy.',
  hostingSettings: 'Site sharing ar HTTPS settings',
  safetyUnavailable: 'Message-er nirapotta tool ekhono toiri hoyni',
  safetyExplanation: 'Key backup, cautious delivery, safety number jachai ar panic wipe ekhono nei. Gopon message-er jonno ei build-er upor nirbhor korben na.',
  hostingSafety: 'Local hosting-er nirapotta',
  hostingSafetyExplanation: 'Visibility, public link ar certificate trust Sites-e ache. Baire share korte sposto podokkhep lage. Beacon file bodlay na.',
  site: 'site',
  sitePlural: 'site',
  open: 'Khulun',
  ready: 'Kholar jonno prostut',
  running: 'Cholche',
  stopped: 'Bondho · khulle chalu hobe',
  starting: 'Chalu hocche',
  crashed: 'Bar bar byartho hoye bondho',
  'needs-runtime': 'Runtime dorkar',
  unknown: 'Obostha jana nei',
  local: 'Shudhu ei computer',
  lan: 'Local network',
  tailscale: 'Tailscale',
  public: 'Public',
  visibilityUnknown: 'Visibility jana nei',
  unavailable: 'Pawa jacche na',
  privateUnavailable: 'Private access nei. OS launcher ba CLI theke khulun. Nicher message ager copy.',
  noMatches: 'Search-er shathe kono site meleni.',
  recipient: 'Jar kache pathaben tar public key',
  loadConversation: 'Kothopokothon khulun',
  chooseConversation: 'People theke bachun ba public key din. Kholar shomoy service jachai hobe.',
  writeMessage: 'Message likhun',
  messageLimit: 'Shorbocho 32 KiB. Queued mane pouchhayni.',
  sendMessage: 'Message pathan',
  yourIdentity: 'Apnar porichoy',
  copyFingerprint: 'Public fingerprint copy korun',
  peopleEmpty: 'Ekhonkar discovery talikay keu nei.',
  peopleLoaded: 'Ekhonkar discovery talika. Nam diye porichoy jachai hoy na.',
  peopleFailed: 'People pawa jacche na. Ager talika ekhon jogajog-er proman noy.',
  messagesFailed: 'Messages pawa jacche na. Nicher message ager copy, refresh hoyni.',
  noMessages: 'Ei kothopokothone joma message nei.',
  reachable: 'Jogajog kora jay',
  notReachable: 'Ekhon jogajog nei',
  lastSeen: 'Shesh dekha',
  messageContact: 'Message',
  legacyPeer: 'Ag-er Beacon · sign chara khobor; message pathano jabe na',
  queued: 'Opekkhay',
  delivered: 'Pouchheche',
  failed: 'Byartho',
  sending: 'Message joma hocche...',
  messageAccepted: 'Message joma hoyeche. Delivery obostha niche ache.',
  sendFailed: 'Grohon hoyeche kina jana jayni. Lekha bodlayni; abar pathanor age kothopokothon dekhun.',
  loading: 'Load hocche...',
  from: 'Theke',
  at: 'Shomoy'
};

function preference(key, value) {
  try {
    if (value === undefined) return localStorage.getItem(key);
    localStorage.setItem(key, value);
  } catch {}
  return null;
}

let language = preference('beacon.lang') || (navigator.language?.startsWith('bn') ? 'bn' : 'en');

if (language !== 'bn') language = 'en';

let activeArea = 'home';

let lastStatus = null;

const areaNames = [ 'home', 'messages', 'people', 'sites', 'network', 'safety' ];

function text(key) {
  return (language === 'bn' ? BN : EN)[key] || EN[key] || key;
}

function applyLanguage() {
  document.documentElement.lang = language === 'bn' ? 'bn-Latn' : 'en';
  document.querySelectorAll('[data-i18n]').forEach(node => {
    node.textContent = text(node.dataset.i18n);
  });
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
  document.querySelectorAll('nav[aria-label="Application"] a').forEach(link => {
    if (link.hash === `#${activeArea}`) link.setAttribute('aria-current', 'page'); else link.removeAttribute('aria-current');
  });
  document.querySelector('#page-title').textContent = text(activeArea);
  if (focus) document.querySelector('#page-title').focus();
  pollDomain();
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

document.querySelector('#language-toggle').addEventListener('click', () => {
  language = language === 'en' ? 'bn' : 'en';
  preference('beacon.lang', language);
  applyLanguage();
  render();
  renderLocalFacts();
  renderPeople();
  renderMessages();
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

function initials(name) {
  return name.split(/\s+/).filter(Boolean).slice(0, 2).map(part => part[0]).join('').toUpperCase();
}

function formatSize(bytes) {
  if (!Number.isFinite(bytes) || bytes < 1) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(bytes < 10 * 1024 * 1024 ? 1 : 0)} MB`;
}

function formatModified(milliseconds) {
  if (!milliseconds) return '';
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium'
  }).format(new Date(milliseconds));
}

async function restartApp(item, button) {
  if (button) {
    button.disabled = true;
    button.textContent = 'Restarting…';
  }
  try {
    await postSharing(`/_beacon/api/apps/${encodeURIComponent(item.slug)}/restart`, {});
    await loadApps();
  } catch (error) {
    warningNotice.querySelector('p').textContent = error.message;
    warningNotice.hidden = false;
    if (button) {
      button.disabled = false;
      button.textContent = 'Restart';
    }
  }
}

async function updateAppSettings(item, change) {
  try {
    await postSharing(`/_beacon/api/apps/${encodeURIComponent(item.slug)}/settings`, change);
    await loadApps();
  } catch (error) {
    warningNotice.querySelector('p').textContent = error.message;
    warningNotice.hidden = false;
  }
}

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
    button.textContent = 'Copied';
    window.setTimeout(() => {
      button.textContent = original;
    }, 1200);
  }
}

function showQR(targetURL, label = 'Open this address') {
  currentQRURL = new URL(targetURL, window.location.href).href;
  qrImage.src = `/_beacon/api/qr?url=${encodeURIComponent(currentQRURL)}`;
  qrAddress.textContent = currentQRURL;
  document.querySelector('#qr-title').textContent = label;
  if (typeof qrDialog.showModal === 'function') qrDialog.showModal(); else qrDialog.setAttribute('open', '');
}

function actionButton(label, action) {
  const button = document.createElement('button');
  button.type = 'button';
  button.textContent = label;
  button.dataset.action = action;
  return button;
}

function addonCard(addon) {
  const card = document.createElement('section');
  card.className = 'addon-card';
  const heading = document.createElement('h3');
  heading.textContent = `${addon.title} ${addon.version || ''}`.trim();
  const description = document.createElement('p');
  description.textContent = addon.description || 'Optional files Beacon needs to run this kind of app.';
  const state = document.createElement('p');
  state.className = 'addon-state';
  if (addon.busy) state.textContent = addon.progress > 0 ? `Working… ${addon.progress}%` : 'Working…'; else if (addon.message) state.textContent = addon.message; else if (addon.running) state.textContent = 'Installed · running'; else if (addon.installed) state.textContent = 'Installed · stopped'; else state.textContent = addon.available ? 'Not installed' : addon.message || 'Not available on this computer';
  const actions = document.createElement('div');
  actions.className = 'addon-actions';
  if (addon.available && !addon.installed) actions.append(actionButton('Install', 'install-addon'));
  if (addon.installed && addon.name !== 'php') actions.append(actionButton(addon.running ? 'Stop' : 'Start', addon.running ? 'stop-addon' : 'start-addon'));
  if (addon.installed && addon.name === 'php' && !addon.running) actions.append(actionButton('Start', 'start-addon'));
  if (addon.installed) actions.append(actionButton('Remove', 'remove-addon'));
  for (const button of actions.querySelectorAll('button')) {
    button.addEventListener('click', async () => {
      const action = button.dataset.action.replace('-addon', '');
      if (action === 'remove') {
        const warning = addon.name === 'php' ? 'Removing the PHP pack deletes the downloaded PHP files. Your apps and their files are untouched.' : `Removing ${addon.title} deletes the downloaded ${addon.title} files and Beacon-managed database data. Your apps and their files are untouched.`;
        const confirmed = window.confirm(warning);
        if (!confirmed) return;
      }
      button.disabled = true;
      state.textContent = action === 'install' ? 'Downloading and verifying…' : `${action[0].toUpperCase()}${action.slice(1)}ing…`;
      try {
        await postSharing(`/_beacon/api/addons/${encodeURIComponent(addon.name)}`, {
          action: action
        });
        await refreshAddons();
      } catch (error) {
        state.textContent = error.message;
        button.disabled = false;
      }
    });
  }
  if (addon.connection) {
    const connection = document.createElement('code');
    connection.className = 'addon-connection';
    connection.textContent = addon.connection;
    connection.title = 'Click to copy the address apps use to connect';
    connection.addEventListener('click', () => copyText(addon.connection, connection));
    card.append(heading, description, state, connection, actions);
  } else {
    card.append(heading, description, state, actions);
  }
  return card;
}

async function refreshAddons() {
  const response = await apiFetch('/_beacon/api/addons');
  if (!response.ok) throw new Error((await response.text()).trim() || 'Beacon could not load add-ons. Try again.');
  const addons = await response.json();
  addonsList.replaceChildren(...addons.map(addonCard));
  const busy = addons.some(addon => addon.busy);
  if (addonsWereBusy && !busy) await Promise.all([ loadApps(), loadStatus() ]);
  addonsWereBusy = busy;
  window.clearTimeout(addonsRefreshTimer);
  addonsRefreshTimer = 0;
  if (busy && !addonsPanel.hidden) {
    addonsRefreshTimer = window.setTimeout(() => {
      refreshAddons().catch(() => {
        addonsList.textContent = 'Beacon could not refresh add-on progress.';
      });
    }, 500);
  }
}

function lastLogLines(logs, maximum = 50) {
  return String(logs || '').trimEnd().split(/\r?\n/).slice(-maximum).join('\n');
}

function fetchLogs(item) {
  return apiFetch(`/_beacon/api/logs/${encodeURIComponent(item.slug)}`).then(response => {
    if (!response.ok) throw new Error('Beacon could not load these logs. Try again.');
    return response.json();
  });
}

function refreshLogs() {
  if (!currentLogApp) return;
  logState.textContent = 'Loading the latest output…';
  fetchLogs(currentLogApp).then(snapshot => {
    const attempts = snapshot.attempts === 1 ? '1 start' : `${snapshot.attempts || 0} starts`;
    logState.textContent = `${snapshot.status || currentLogApp.status || 'ready'} · ${attempts}`;
    logOutput.textContent = snapshot.logs || 'This app has not written any output yet.';
  }).catch(() => {
    logState.textContent = 'Beacon could not refresh these logs.';
    logOutput.textContent = 'Try again in a moment.';
  });
}

function showLogs(item) {
  currentLogApp = item;
  logTitle.textContent = `${item.name || item.slug} logs`;
  logState.textContent = 'Loading the latest output…';
  logOutput.textContent = 'Loading…';
  if (typeof logDialog.showModal === 'function') logDialog.showModal(); else logDialog.setAttribute('open', '');
  refreshLogs();
}

function databaseCell(value) {
  if (value === null) return 'NULL';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

async function showDatabase(item, file) {
  databaseTitle.textContent = `${file} · ${item.name || item.slug}`;
  databaseState.textContent = 'Loading the first 100 rows from each table…';
  databaseContent.replaceChildren();
  if (typeof databaseDialog.showModal === 'function') databaseDialog.showModal(); else databaseDialog.setAttribute('open', '');
  try {
    const response = await apiFetch(`/_beacon/api/databases/${encodeURIComponent(item.slug)}?file=${encodeURIComponent(file)}`);
    if (!response.ok) throw new Error((await response.text()).trim() || 'Beacon could not read this database. Try again.');
    const snapshot = await response.json();
    const tables = snapshot.tables || [];
    databaseState.textContent = tables.length ? `${tables.length} ${tables.length === 1 ? 'table' : 'tables'} · read-only` : 'This database has no user tables.';
    const sections = tables.map(table => {
      const section = document.createElement('section');
      const heading = document.createElement('h3');
      heading.textContent = `${table.name} · ${(table.rows || []).length} rows shown`;
      const scroller = document.createElement('div');
      scroller.className = 'database-table-scroll';
      const grid = document.createElement('table');
      const header = document.createElement('thead');
      const headerRow = document.createElement('tr');
      (table.columns || []).forEach(column => {
        const cell = document.createElement('th');
        cell.scope = 'col';
        cell.textContent = column;
        headerRow.append(cell);
      });
      header.append(headerRow);
      const body = document.createElement('tbody');
      (table.rows || []).forEach(row => {
        const tableRow = document.createElement('tr');
        row.forEach(value => {
          const cell = document.createElement('td');
          cell.textContent = databaseCell(value);
          tableRow.append(cell);
        });
        body.append(tableRow);
      });
      grid.append(header, body);
      scroller.append(grid);
      section.append(heading, scroller);
      return section;
    });
    databaseContent.replaceChildren(...sections);
  } catch (error) {
    databaseState.textContent = error.message || 'Beacon could not read this database.';
  }
}

function appCard(item, index) {
  const article = document.createElement('article');
  article.className = 'app-card';
  article.dataset.selected = String(index === selected);
  article.dataset.status = item.status || 'ready';
  article.dataset.hidden = String(Boolean(item.hidden));
  const pathURL = item.urls?.path || `/${encodeURIComponent(item.slug)}/`;
  const ownURL = item.urls?.own || '';
  const targetURL = item.prefers_own_port && ownURL ? ownURL : pathURL;
  const link = document.createElement('a');
  link.href = targetURL;
  link.dataset.appLink = '';
  const icon = document.createElement('div');
  icon.className = 'app-icon';
  if (item.icon_kind === 'image') {
    const image = document.createElement('img');
    image.src = item.icon;
    image.alt = '';
    icon.append(image);
  } else {
    icon.textContent = item.icon || initials(item.name || item.slug);
  }
  const name = document.createElement('h3');
  name.textContent = item.name || item.slug;
  const description = document.createElement('p');
  if (item.status === 'crashed') description.textContent = 'This app stopped after five starts. Its latest output is below.'; else if (item.status === 'needs-runtime') description.textContent = `This app needs ${item.runtime || 'its runtime'} installed before it can open.`; else if (item.status === 'stopped') description.textContent = 'This app starts when you open it.'; else if (item.status === 'starting') description.textContent = 'This app is starting…'; else description.textContent = item.description || item.heading || 'Ready to open on this device.';
  const meta = document.createElement('div');
  meta.className = 'card-meta';
  meta.innerHTML = '<span class="online-dot"></span>';
  meta.append(document.createTextNode([ item.type || 'static', item.status || 'ready', ...item.tags || [], formatSize(item.size), formatModified(item.mtime) ].filter(Boolean).join(' · ')));
  link.append(icon, name, description);
  if (item.prefers_own_port && ownURL) {
    const rescue = document.createElement('p');
    rescue.className = 'own-port-note';
    rescue.textContent = 'This app expects to live at the root, so Beacon is serving it on its own port.';
    link.append(rescue);
  }
  if (item.status === 'crashed') {
    const preview = document.createElement('pre');
    preview.className = 'crash-preview';
    preview.textContent = 'Loading the last 50 lines…';
    link.append(preview);
    fetchLogs(item).then(snapshot => {
      preview.textContent = lastLogLines(snapshot.logs) || 'No error output was captured.';
    }).catch(() => {
      preview.textContent = 'Logs are temporarily unavailable.';
    });
  }
  link.append(meta);
  const toggle = document.createElement('button');
  toggle.type = 'button';
  toggle.className = 'card-actions-toggle';
  toggle.textContent = '⋯';
  toggle.setAttribute('aria-label', `Actions for ${item.name || item.slug}`);
  const actionsOpen = openActionsSlug === item.slug;
  toggle.setAttribute('aria-expanded', String(actionsOpen));
  const menu = document.createElement('div');
  menu.className = 'card-actions';
  menu.hidden = !actionsOpen;
  article.dataset.actionsOpen = String(actionsOpen);
  const openLabel = item.prefers_own_port && ownURL ? 'Open on its own port' : 'Open';
  menu.append(actionButton(openLabel, 'open'));
  if (ownURL && !item.prefers_own_port) menu.append(actionButton('Open on its own port', 'open-own'));
  if (item.prefers_own_port && ownURL) menu.append(actionButton('Use the short URL anyway', 'open-path'));
  menu.append(actionButton('Copy link', 'copy'), actionButton('Show QR', 'qr'));
  menu.append(actionButton('Open folder', 'open-folder'));
  menu.append(actionButton(item.pinned ? 'Unpin' : 'Pin to top', 'pin'));
  menu.append(actionButton(item.hidden ? 'Unhide' : 'Hide from index', 'hide'));
  if (item.type === 'command') {
    menu.append(actionButton('View logs', 'logs'));
    if (item.status !== 'starting') menu.append(actionButton('Restart', 'restart'));
  }
  (item.databases || []).forEach(file => {
    const browse = actionButton(`Browse database · ${file}`, 'database');
    browse.dataset.file = file;
    menu.append(browse);
  });
  toggle.addEventListener('click', event => {
    event.stopPropagation();
    const opening = menu.hidden;
    document.querySelectorAll('.card-actions').forEach(other => {
      other.hidden = true;
    });
    document.querySelectorAll('.card-actions-toggle').forEach(other => {
      other.setAttribute('aria-expanded', 'false');
    });
    document.querySelectorAll('.app-card').forEach(other => {
      other.dataset.actionsOpen = 'false';
    });
    openActionsSlug = opening ? item.slug : '';
    menu.hidden = !opening;
    toggle.setAttribute('aria-expanded', String(opening));
    article.dataset.actionsOpen = String(opening);
  });
  menu.addEventListener('click', async event => {
    const button = event.target.closest('[data-action]');
    if (!button) return;
    const absoluteURL = new URL(targetURL, window.location.href).href;
    if (button.dataset.action === 'open') window.location.assign(absoluteURL);
    if (button.dataset.action === 'open-own' && ownURL) window.location.assign(new URL(ownURL, window.location.href).href);
    if (button.dataset.action === 'open-path') window.location.assign(new URL(pathURL, window.location.href).href);
    if (button.dataset.action === 'copy') copyText(absoluteURL, button);
    if (button.dataset.action === 'qr') showQR(absoluteURL, item.name || item.slug);
    if (button.dataset.action === 'open-folder') {
      try {
        await postSharing('/_beacon/api/open-folder', {
          slug: item.slug
        });
      } catch (error) {
        warningNotice.querySelector('p').textContent = error.message;
        warningNotice.hidden = false;
      }
    }
    if (button.dataset.action === 'pin') await updateAppSettings(item, {
      pinned: !item.pinned
    });
    if (button.dataset.action === 'hide') {
      const confirmed = item.hidden || window.confirm(`Hide ${item.name || item.slug} from the dashboard? You can show hidden apps again beside the app count.`);
      if (confirmed) await updateAppSettings(item, {
        hidden: !item.hidden
      });
    }
    if (button.dataset.action === 'logs') showLogs(item);
    if (button.dataset.action === 'restart') await restartApp(item, button);
    if (button.dataset.action === 'database') showDatabase(item, button.dataset.file);
    menu.hidden = true;
    toggle.setAttribute('aria-expanded', 'false');
    article.dataset.actionsOpen = 'false';
    openActionsSlug = '';
  });
  article.append(link);
  if (item.status === 'crashed') {
    const restart = actionButton('Restart', 'restart-visible');
    restart.className = 'card-restart';
    restart.addEventListener('click', () => restartApp(item, restart));
    article.append(restart);
  }
  if (item.status === 'needs-runtime') {
    const runtime = (item.runtime || '').toLowerCase();
    const install = actionButton(runtime === 'php' ? 'Install PHP from Add-ons' : `Get ${runtime || 'runtime'} install help`, 'runtime-help');
    install.className = 'card-runtime';
    install.addEventListener('click', () => {
      if (runtime === 'php') setAddonsOpen(true); else if (runtime === 'node') window.open('https://nodejs.org/en/download', '_blank', 'noopener'); else if (runtime === 'python') window.open('https://www.python.org/downloads/', '_blank', 'noopener'); else window.open('https://github.com/tanzir71/beacon#command-apps', '_blank', 'noopener');
    });
    article.append(install);
  }
  article.append(toggle, menu);
  return article;
}

function render() {
  renderHomeSites();
  if (appsState !== 'ready') return;
  const query = search.value.trim().toLowerCase();
  const hiddenCount = apps.filter(item => item.hidden).length;
  visible = apps.filter(item => (showHidden || !item.hidden) && (!query || [ item.name, item.description, item.title, item.heading, item.slug, ...item.tags || [] ].some(value => value?.toLowerCase().includes(query))));
  if (!visible.some(item => item.slug === openActionsSlug)) openActionsSlug = '';
  selected = Math.max(0, Math.min(selected, visible.length - 1));
  grid.replaceChildren(...visible.map(appCard));
  if (!visible.length && apps.length) {
    const message = document.createElement('p');
    message.textContent = text('noMatches');
    grid.append(message);
  }
  grid.setAttribute('aria-busy', 'false');
  empty.hidden = apps.length !== 0;
  errorState.hidden = true;
  hiddenAppsToggle.hidden = hiddenCount === 0;
  hiddenAppsToggle.textContent = showHidden ? 'Hide hidden apps' : `Show ${hiddenCount} hidden`;
  hiddenAppsToggle.setAttribute('aria-pressed', String(showHidden));
  const shownCount = apps.length - (showHidden ? 0 : hiddenCount);
  count.textContent = `${shownCount} ${text(shownCount === 1 ? 'site' : 'sitePlural')}`;
}

function sharingRow(item) {
  const row = document.createElement('div');
  row.className = 'sharing-row';
  const labels = {
    loopback: 'This computer',
    lan: 'Local network',
    mdns: 'Easy local address',
    'https-loopback': 'This computer · HTTPS',
    'https-lan': 'Local network · HTTPS',
    'https-mdns': 'Easy local address · HTTPS',
    tailscale: 'Tailscale',
    current: 'Current address'
  };
  const details = document.createElement('div');
  details.className = 'sharing-details';
  const name = document.createElement('span');
  name.className = 'sharing-name';
  name.textContent = labels[item.kind] || item.kind;
  details.append(name);
  if (!item.url) {
    const message = document.createElement('p');
    message.textContent = item.message || 'This sharing option is not available yet.';
    details.append(message);
    if (item.kind === 'tailscale' && item.message?.toLowerCase().includes('not installed')) {
      const install = document.createElement('a');
      install.href = 'https://tailscale.com/download';
      install.target = '_blank';
      install.rel = 'noopener';
      install.textContent = 'Get Tailscale';
      details.append(install);
    }
    row.append(details);
    return row;
  }
  const link = document.createElement('a');
  link.href = item.url;
  link.textContent = item.url;
  details.append(link);
  const copy = actionButton('Copy', 'copy');
  const qr = actionButton('QR', 'qr');
  copy.className = 'mini-button';
  qr.className = 'mini-button';
  copy.addEventListener('click', () => copyText(item.url, copy));
  qr.addEventListener('click', () => showQR(item.url, 'Open Beacon'));
  row.append(details, copy, qr);
  if (item.kind === 'tailscale') {
    const secure = item.url.startsWith('https://');
    const toggle = actionButton(secure ? 'Turn off tailnet HTTPS' : 'Use HTTPS anywhere', 'tailscale-serve');
    toggle.className = 'mini-button wide-action';
    toggle.addEventListener('click', async () => {
      toggle.disabled = true;
      try {
        await postSharing('/_beacon/api/sharing/tailscale', {
          enabled: !secure
        });
        await reloadSharingState();
      } catch (error) {
        toggle.textContent = error.message;
        toggle.disabled = false;
      }
    });
    row.append(toggle);
  }
  return row;
}

function renderFunnelApps() {
  if (!apps.length) {
    funnelApps.textContent = 'Add an app before creating a public link.';
    return;
  }
  const rows = apps.filter(item => !item.hidden || activeFunnels.has(item.slug)).map(item => {
    const active = activeFunnels.get(item.slug);
    const row = document.createElement('div');
    row.className = 'funnel-app-row';
    const details = document.createElement('div');
    details.className = 'funnel-app-details';
    const name = document.createElement('strong');
    name.textContent = `${item.name || item.slug}${item.hidden ? ' (hidden)' : ''}`;
    const state = document.createElement('span');
    state.textContent = active?.url || 'Not public';
    details.append(name, state);
    const actions = document.createElement('div');
    actions.className = 'funnel-app-actions';
    if (active?.url) {
      const copy = actionButton('Copy', 'copy-public');
      copy.className = 'mini-button';
      copy.addEventListener('click', () => copyText(active.url, copy));
      const qr = actionButton('QR', 'qr-public');
      qr.className = 'mini-button';
      qr.addEventListener('click', () => showQR(active.url, `${item.name || item.slug} public link`));
      const stop = actionButton('Stop', 'funnel-stop');
      stop.className = 'mini-button';
      stop.addEventListener('click', () => changeFunnel(item, false));
      actions.append(copy, qr, stop);
    } else {
      const share = actionButton('Share…', 'funnel-start');
      share.className = 'mini-button';
      share.addEventListener('click', () => showFunnelConfirmation(item));
      actions.append(share);
    }
    row.append(details, actions);
    return row;
  });
  funnelApps.replaceChildren(...rows);
}

async function postSharing(path, payload) {
  if (!csrfToken) await loadStatus();
  if (!csrfToken) throw new Error('Refresh the dashboard and try again.');
  const response = await apiFetch(path, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-Beacon-CSRF': csrfToken
    },
    body: JSON.stringify(payload)
  });
  if (!response.ok) {
    const detail = (await response.text()).trim();
    throw new Error(detail || 'Beacon could not change this setting. Try again.');
  }
  return response;
}

function showFunnelConfirmation(item) {
  currentFunnelApp = item;
  funnelSlug.textContent = item.slug;
  funnelConfirmation.value = '';
  funnelConfirm.disabled = true;
  funnelState.textContent = '';
  document.querySelector('#funnel-title').textContent = `Share ${item.name || item.slug} publicly?`;
  if (typeof funnelDialog.showModal === 'function') funnelDialog.showModal(); else funnelDialog.setAttribute('open', '');
  funnelConfirmation.focus();
}

async function changeFunnel(item, enabled, confirmation = '') {
  try {
    await postSharing(`/_beacon/api/sharing/funnel/${encodeURIComponent(item.slug)}`, {
      enabled: enabled,
      confirmation: confirmation
    });
    await reloadSharingState();
    if (enabled) funnelDialog.close();
  } catch (error) {
    if (enabled) funnelState.textContent = error.message; else {
      dismissedWarningText = '';
      warningNotice.querySelector('p').textContent = error.message;
      warningNotice.hidden = false;
    }
  }
}

async function refreshSharing() {
  const response = await apiFetch('/_beacon/api/urls');
  if (!response.ok) throw new Error('Beacon could not load sharing addresses. Try again.');
  const items = await response.json();
  sharingURLs.replaceChildren(...items.map(sharingRow));
}

async function reloadSharingState() {
  await Promise.all([ loadStatus(), refreshSharing() ]);
}

function renderLocalHTTPS(status = {}) {
  localHTTPSToggle.textContent = status.enabled ? 'Turn off local HTTPS' : 'Enable local HTTPS';
  localHTTPSToggle.dataset.enabled = String(Boolean(status.enabled));
  localTrustToggle.hidden = !status.root_available;
  localRootDownload.hidden = !status.root_available;
  localTrustToggle.textContent = status.trust_installed ? 'Remove local trust' : 'Trust on this computer';
  localTrustToggle.dataset.installed = String(Boolean(status.trust_installed));
  if (status.warning) localHTTPSState.textContent = status.warning; else if (status.enabled) localHTTPSState.textContent = `Local HTTPS is on at port ${status.port}. HTTP stays available.`; else localHTTPSState.textContent = 'Local HTTPS is off. HTTP stays the default.';
}

function setSharingOpen(open) {
  sharingPanel.hidden = !open;
  sharingToggle.setAttribute('aria-expanded', String(open));
  if (open) {
    setAddonsOpen(false);
    sharingClose.focus();
  } else if (sharingPanel.contains(document.activeElement)) {
    sharingToggle.focus();
  }
}

function setAddonsOpen(open) {
  addonsPanel.hidden = !open;
  addonsToggle.setAttribute('aria-expanded', String(open));
  if (!open) {
    window.clearTimeout(addonsRefreshTimer);
    addonsRefreshTimer = 0;
  }
  if (open) {
    setSharingOpen(false);
    refreshAddons().catch(() => {
      addonsList.textContent = 'Beacon could not load add-ons.';
    });
    addonsClose.focus();
  } else if (addonsPanel.contains(document.activeElement)) {
    addonsToggle.focus();
  }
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
    const confirmed = window.confirm('Stopping trust makes browsers on this computer warn about Beacon again. Local HTTPS, Beacon\'s certificate files, and your apps are unchanged.');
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
  funnelState.textContent = 'Creating the temporary public link…';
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
    if (!response.ok) throw new Error('Beacon could not load your apps. Try again.');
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
    count.textContent = 'Unavailable';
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
  rescanApps.textContent = 'Rescanning…';
  try {
    await postSharing('/_beacon/api/rescan', {});
    await loadApps();
  } catch (error) {
    warningNotice.querySelector('p').textContent = error.message;
    warningNotice.hidden = false;
  } finally {
    rescanApps.disabled = false;
    rescanApps.textContent = 'Rescan apps';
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
  return seconds > 0 && Number.isFinite(date.getTime()) ? date.toLocaleString(language === 'bn' ? 'bn-Latn' : 'en') : text('unknown');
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
  if (selectedPeer) drafts.set(selectedPeer, messageBody.value);
  selectedPeer = peer.trim();
  peerInput.value = selectedPeer;
  messageBody.value = drafts.get(selectedPeer) || '';
  conversationFailed = false;
  sendState.textContent = '';
  renderMessages();
}

function renderMessages() {
  const messages = conversations.get(selectedPeer);
  document.querySelector('#conversation-state').textContent = text(!selectedPeer ? 'chooseConversation' : conversationFailed || (!messages ? 'loading' : messages.length ? 'messages' : 'noMessages'));
  document.querySelector('#message-compose').hidden = !messages;
  document.querySelector('#message-send').disabled = sendingMessage;
  const signature = JSON.stringify([ language, selectedPeer, messages ]);
  if (messageList.dataset.snapshot === signature) return;
  messageList.dataset.snapshot = signature;
  const atBottom = messageList.scrollHeight - messageList.scrollTop - messageList.clientHeight < 80;
  messageList.replaceChildren(...(messages || []).map(message => {
    const article = document.createElement('article');
    article.className = 'message-row';
    const body = document.createElement('p');
    body.className = 'message-body';
    body.textContent = message.body;
    const details = document.createElement('p');
    const status = message.status || 'unknown';
    const mark = status === 'delivered' ? '✓' : status === 'failed' ? '!' : '○';
    details.textContent = [ `${text('from')}: ${message.from}`, `${text('at')}: ${timestamp(message.created_at)}`, `${mark} ${[ 'queued', 'delivered', 'failed' ].includes(status) ? text(status) : status}`, message.path ].filter(Boolean).join(' · ');
    article.append(body, details);
    return article;
  }));
  if (atBottom) messageList.scrollTop = messageList.scrollHeight;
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
  if ((new TextEncoder).encode(body).length > 32768) {
    sendState.textContent = text('messageLimit');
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

applyLanguage();

switchArea();

loadApps();

if ('EventSource' in window) {
  const appEvents = new EventSource('/_beacon/api/events');
  appEvents.addEventListener('apps-changed', () => {
    loadApps();
    loadStatus().catch(() => {});
  });
}

async function loadStatus() {
  const response = await apiFetch('/_beacon/api/status');
  if (!response.ok) throw new Error('Beacon could not load its status. Try again.');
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
    publicSharingWarning.querySelector('p').textContent = publicWarnings.map(warning => warning.replace('public_sharing_active:', 'Public sharing is active.')).join(' ');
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
    updateNotice.querySelector('p').textContent = `Beacon ${status.update.version} is available. Nothing is downloaded automatically.`;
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

refreshSharing().catch(() => {
  sharingURLs.textContent = 'No verified address is available yet.';
});
