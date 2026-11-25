if (location.hash.startsWith('#operator=')) {
const e = /^#operator=([a-f0-9]{64})$/i.exec(location.hash);
try {
e && sessionStorage.setItem('beacon.operator', e[1]);
} catch {}
history.replaceState(null, '', '#home');
}

function apiFetch(e, t = {}) {
const n = new URL(e, location.href);
const a = new Headers(t.headers);
if (a.delete('X-Beacon-Operator'), n.origin === location.origin && n.pathname.startsWith('/_beacon/api/')) try {
const e = sessionStorage.getItem('beacon.operator');
/^[a-f0-9]{64}$/i.test(e || '') && a.set('X-Beacon-Operator', e);
} catch {}
return fetch(n, {
...t,
headers: a,
redirect: 'error'
});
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
loadingSites: 'Loading local sites...',
addFolder: 'Add a folder',
manageSites: 'Manage sites',
reachUnknown: 'Reach is not measured',
reachExplanation: 'No reach measurement here. Open People for discovery facts; local sites work independently.',
notAvailable: 'Not available yet',
beyond: 'Beyond this computer',
beyondExplanation: 'Open People or Messages for available services. Remote sites are unavailable. Local addresses do not prove reach.',
viewNetwork: 'View network development status',
sitesIntro: 'Your local sites and their hosting controls.',
noSites: 'No local sites added',
folderInstructions: 'Register only a folder you own or may host. Files are read in place, without uploading or modifying them.',
folderLimit: 'Paste the absolute path of an existing folder on this computer. Local access is required.',
folderPath: 'Absolute path of an existing folder',
registerFolder: 'Register folder',
folderRegistered: 'Folder registered. See Home or Sites for the current list.',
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
loadingSites: 'Local site load hocche...',
addFolder: 'Folder jog korun',
manageSites: 'Site manage korun',
reachUnknown: 'Reach mapa hocche na',
reachExplanation: 'Ekhane reach mapa hoy na. Discovery People-e dekhun. Local site alada kaj kore.',
notAvailable: 'Ekhono pawa jay na',
beyond: 'Ei computer-er baire',
beyondExplanation: 'Service dekhte People ba Messages khulun. Remote site nei. Local address reach-er proman noy.',
viewNetwork: 'Network-er development obostha dekhun',
sitesIntro: 'Apnar local site ebong hosting control.',
noSites: 'Kono local site jog kora hoyni',
folderInstructions: 'Nijer ba onumoti ache emon folder register korun. File eki jaygay pore; upload ba bodlay na.',
folderLimit: 'Ei computer-er bidyoman folder-er puro path din. Register korte ei computer thekei khulte hobe.',
folderPath: 'Bidyoman folder-er puro path',
registerFolder: 'Folder register korun',
folderRegistered: 'Folder register hoyeche. Talika Home ba Sites-e dekhun.',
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

function preference(e, t) {
try {
if (void 0 === t) return localStorage.getItem(e);
localStorage.setItem(e, t);
} catch {}
return null;
}

let language = preference('beacon.lang') || (navigator.language?.startsWith('bn') ? 'bn' : 'en');

'bn' !== language && (language = 'en');

let activeArea = 'home';

let lastStatus = null;

const areaNames = [ 'home', 'messages', 'people', 'sites', 'network', 'safety' ];

function text(e) {
return ('bn' === language ? BN : EN)[e] || EN[e] || e;
}

function applyLanguage() {
document.documentElement.lang = 'bn' === language ? 'bn-Latn' : 'en', document.querySelectorAll('[data-i18n]').forEach(e => {
e.textContent = text(e.dataset.i18n);
}), document.querySelector('#page-title').textContent = text(activeArea), updateThemeLabel();
}

function updateThemeLabel() {
const e = document.documentElement.dataset.beaconTheme;
document.querySelector('#theme-toggle').textContent = text('dark' === e ? 'themeDark' : 'light' === e ? 'themeLight' : 'themeAuto');
}

const rememberedTheme = preference('beacon.theme');

function switchArea(e = !1) {
const t = location.hash.slice(1);
activeArea = areaNames.includes(t) ? t : 'home', setSharingOpen(!1), setAddonsOpen(!1), areaNames.forEach(e => {
document.querySelector(`#area-${e}`).hidden = e !== activeArea;
}), document.querySelectorAll('nav[aria-label="Application"] a').forEach(e => {
e.hash === `#${activeArea}` ? e.setAttribute('aria-current', 'page') : e.removeAttribute('aria-current');
}), document.querySelector('#page-title').textContent = text(activeArea), e && document.querySelector('#page-title').focus(), pollDomain();
}

function renderLocalFacts() {
const e = document.querySelector('#local-network-facts');
if (!lastStatus) return void (e.textContent = text('unavailable'));
const t = [ `HTTP: ${lastStatus.ports?.http || text('unknown')}` ];
lastStatus.network?.lan_ip && t.push(`LAN: ${lastStatus.network.lan_ip}`), lastStatus.https?.enabled && t.push(`HTTPS: ${lastStatus.https.port}`), e.textContent = t.join(' · ');
}

function renderHomeSites() {
const e = document.querySelector('#home-sites');
const t = 'failed' === appsState;
const n = apps.filter(item => !item.hidden);
if (e.replaceChildren(), e.setAttribute('aria-busy', String('loading' === appsState)), 'loading' !== appsState) {
if (document.querySelector('#home-count').textContent = t ? text('unavailable') : `${n.length} ${text(1 === n.length ? 'site' : 'sitePlural')}`, t || !n.length) {
const n = document.createElement('p');
return n.textContent = text(t ? 'sitesError' : 'noSites'), void e.append(n);
}
for (const item of n) {
const t = document.createElement('article');
t.className = 'home-site';
const n = document.createElement('div');
const a = document.createElement('h3');
a.textContent = item.name || item.slug;
const o = document.createElement('p');
o.textContent = `${text('site')} · ${text([ 'local', 'lan', 'tailscale', 'public' ].includes(item.visibility) ? item.visibility : 'visibilityUnknown')}`;
const s = document.createElement('span');
s.className = 'site-state', s.textContent = text([ 'ready', 'running', 'stopped', 'starting', 'crashed', 'needs-runtime' ].includes(item.status) ? item.status : 'unknown'), n.append(a, o, s), t.append(n);
const r = item.prefers_own_port && item.urls?.own ? item.urls.own : item.urls?.path;
if (r && [ 'ready', 'running', 'stopped' ].includes(item.status)) {
const e = document.createElement('a');
e.className = 'mini-button', e.href = r, e.textContent = text('open'), e.setAttribute('aria-label', `${text('open')} ${item.name || item.slug}`), t.append(e);
} else {
const e = document.createElement('a');
e.className = 'mini-button', e.href = '#sites', e.textContent = text('manageSites'), t.append(e);
}
e.append(t);
}
} else e.textContent = text('loadingSites');
}

[ 'auto', 'dark', 'light' ].includes(rememberedTheme) && (document.documentElement.dataset.beaconTheme = rememberedTheme), window.addEventListener('hashchange', () => {
'#main' !== location.hash && switchArea(!0);
}), document.querySelector('#theme-toggle').addEventListener('click', () => {
const e = [ 'auto', 'dark', 'light' ];
const t = e[(e.indexOf(document.documentElement.dataset.beaconTheme) + 1) % e.length];
document.documentElement.dataset.beaconTheme = t, preference('beacon.theme', t), updateThemeLabel();
}), document.querySelector('#language-toggle').addEventListener('click', () => {
language = 'en' === language ? 'bn' : 'en', preference('beacon.lang', language), applyLanguage(), render(), renderLocalFacts(), renderPeople(), renderMessages();
}), document.querySelectorAll('[data-add-folder]').forEach(e => e.addEventListener('click', () => {
document.querySelector('#folder-state').textContent = '', document.querySelector('#folder-path').removeAttribute('aria-invalid'), document.querySelector('#folder-dialog').showModal(), document.querySelector('#folder-path').focus();
})), document.querySelector('#site-register-form').addEventListener('submit', async e => {
if ('close' === e.submitter?.value) return;
e.preventDefault();
const t = document.querySelector('#folder-register');
const n = document.querySelector('#folder-path');
if (!t.disabled) {
t.disabled = n.readOnly = !0, n.removeAttribute('aria-invalid'), document.querySelector('#folder-state').textContent = text('loading');
try {
await postSharing('/_beacon/api/sites', {
path: n.value.trim()
}), await loadApps(), await loadStatus().catch(() => {
csrfToken = '';
}), document.querySelector('#folder-state').textContent = text('folderRegistered');
} catch (e) {
document.querySelector('#folder-state').textContent = e.message, n.setAttribute('aria-invalid', 'true');
} finally {
t.disabled = n.readOnly = !1, document.querySelector('#folder-dialog').open && n.focus();
}
}
}), document.querySelector('#folder-open').addEventListener('click', async e => {
const t = e.currentTarget;
t.disabled = !0;
try {
await postSharing('/_beacon/api/open-folder', {}), document.querySelector('#folder-state').textContent = text('folderOpened');
} catch (e) {
document.querySelector('#folder-state').textContent = e.message;
} finally {
t.disabled = !1;
}
});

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

let showHidden = !1;

let openActionsSlug = '';

let addonsRefreshTimer = 0;

let addonsWereBusy = !1;

function initials(e) {
return e.split(/\s+/).filter(Boolean).slice(0, 2).map(e => e[0]).join('').toUpperCase();
}

function formatSize(e) {
return !Number.isFinite(e) || e < 1 ? '0 B' : e < 1024 ? `${e} B` : e < 1048576 ? `${Math.round(e / 1024)} KB` : `${(e / 1048576).toFixed(e < 10485760 ? 1 : 0)} MB`;
}

function formatModified(e) {
return e ? new Intl.DateTimeFormat(void 0, {
dateStyle: 'medium'
}).format(new Date(e)) : '';
}

async function restartApp(item, e) {
e && (e.disabled = !0, e.textContent = 'Restarting…');
try {
await postSharing(`/_beacon/api/apps/${encodeURIComponent(item.slug)}/restart`, {}), await loadApps();
} catch (t) {
warningNotice.querySelector('p').textContent = t.message, warningNotice.hidden = !1, e && (e.disabled = !1, e.textContent = 'Restart');
}
}

async function updateAppSettings(item, e) {
try {
await postSharing(`/_beacon/api/apps/${encodeURIComponent(item.slug)}/settings`, e), await loadApps();
} catch (e) {
warningNotice.querySelector('p').textContent = e.message, warningNotice.hidden = !1;
}
}

async function copyText(e, t) {
try {
await navigator.clipboard.writeText(e);
} catch {
const t = document.createElement('textarea');
t.value = e, t.setAttribute('readonly', ''), t.style.position = 'fixed', t.style.opacity = '0', document.body.append(t), t.select(), document.execCommand('copy'), t.remove();
}
if (t) {
const e = t.textContent;
t.textContent = 'Copied', window.setTimeout(() => {
t.textContent = e;
}, 1200);
}
}

function showQR(e, t = 'Open this address') {
currentQRURL = new URL(e, window.location.href).href, qrImage.src = `/_beacon/api/qr?url=${encodeURIComponent(currentQRURL)}`, qrAddress.textContent = currentQRURL, document.querySelector('#qr-title').textContent = t, 'function' == typeof qrDialog.showModal ? qrDialog.showModal() : qrDialog.setAttribute('open', '');
}

function actionButton(e, t) {
const n = document.createElement('button');
return n.type = 'button', n.textContent = e, n.dataset.action = t, n;
}

function addonCard(e) {
const t = document.createElement('section');
t.className = 'addon-card';
const n = document.createElement('h3');
n.textContent = `${e.title} ${e.version || ''}`.trim();
const a = document.createElement('p');
a.textContent = e.description || 'Optional files Beacon needs to run this kind of app.';
const o = document.createElement('p');
o.className = 'addon-state', e.busy ? o.textContent = e.progress > 0 ? `Working… ${e.progress}%` : 'Working…' : e.message ? o.textContent = e.message : e.running ? o.textContent = 'Installed · running' : e.installed ? o.textContent = 'Installed · stopped' : o.textContent = e.available ? 'Not installed' : e.message || 'Not available on this computer';
const s = document.createElement('div');
s.className = 'addon-actions', e.available && !e.installed && s.append(actionButton('Install', 'install-addon')), e.installed && 'php' !== e.name && s.append(actionButton(e.running ? 'Stop' : 'Start', e.running ? 'stop-addon' : 'start-addon')), e.installed && 'php' === e.name && !e.running && s.append(actionButton('Start', 'start-addon')), e.installed && s.append(actionButton('Remove', 'remove-addon'));
for (const t of s.querySelectorAll('button')) t.addEventListener('click', async () => {
const n = t.dataset.action.replace('-addon', '');
if ('remove' === n) {
const t = 'php' === e.name ? 'Removing the PHP pack deletes the downloaded PHP files. Your apps and their files are untouched.' : `Removing ${e.title} deletes the downloaded ${e.title} files and Beacon-managed database data. Your apps and their files are untouched.`;
if (!window.confirm(t)) return;
}
t.disabled = !0, o.textContent = 'install' === n ? 'Downloading and verifying…' : `${n[0].toUpperCase()}${n.slice(1)}ing…`;
try {
await postSharing(`/_beacon/api/addons/${encodeURIComponent(e.name)}`, {
action: n
}), await refreshAddons();
} catch (e) {
o.textContent = e.message, t.disabled = !1;
}
});
if (e.connection) {
const r = document.createElement('code');
r.className = 'addon-connection', r.textContent = e.connection, r.title = 'Click to copy the address apps use to connect', r.addEventListener('click', () => copyText(e.connection, r)), t.append(n, a, o, r, s);
} else t.append(n, a, o, s);
return t;
}

async function refreshAddons() {
const e = await apiFetch('/_beacon/api/addons');
if (!e.ok) throw new Error((await e.text()).trim() || 'Beacon could not load add-ons. Try again.');
const t = await e.json();
addonsList.replaceChildren(...t.map(addonCard));
const n = t.some(e => e.busy);
addonsWereBusy && !n && await Promise.all([ loadApps(), loadStatus() ]), addonsWereBusy = n, window.clearTimeout(addonsRefreshTimer), addonsRefreshTimer = 0, n && !addonsPanel.hidden && (addonsRefreshTimer = window.setTimeout(() => {
refreshAddons().catch(() => {
addonsList.textContent = 'Beacon could not refresh add-on progress.';
});
}, 500));
}

function lastLogLines(e, t = 50) {
return String(e || '').trimEnd().split(/\r?\n/).slice(-t).join('\n');
}

function fetchLogs(item) {
return apiFetch(`/_beacon/api/logs/${encodeURIComponent(item.slug)}`).then(e => {
if (!e.ok) throw new Error('Beacon could not load these logs. Try again.');
return e.json();
});
}

function refreshLogs() {
currentLogApp && (logState.textContent = 'Loading the latest output…', fetchLogs(currentLogApp).then(e => {
const t = 1 === e.attempts ? '1 start' : `${e.attempts || 0} starts`;
logState.textContent = `${e.status || currentLogApp.status || 'ready'} · ${t}`, logOutput.textContent = e.logs || 'This app has not written any output yet.';
}).catch(() => {
logState.textContent = 'Beacon could not refresh these logs.', logOutput.textContent = 'Try again in a moment.';
}));
}

function showLogs(item) {
currentLogApp = item, logTitle.textContent = `${item.name || item.slug} logs`, logState.textContent = 'Loading the latest output…', logOutput.textContent = 'Loading…', 'function' == typeof logDialog.showModal ? logDialog.showModal() : logDialog.setAttribute('open', ''), refreshLogs();
}

function databaseCell(e) {
return null === e ? 'NULL' : 'object' == typeof e ? JSON.stringify(e) : String(e);
}

async function showDatabase(item, e) {
databaseTitle.textContent = `${e} · ${item.name || item.slug}`, databaseState.textContent = 'Loading the first 100 rows from each table…', databaseContent.replaceChildren(), 'function' == typeof databaseDialog.showModal ? databaseDialog.showModal() : databaseDialog.setAttribute('open', '');
try {
const t = await apiFetch(`/_beacon/api/databases/${encodeURIComponent(item.slug)}?file=${encodeURIComponent(e)}`);
if (!t.ok) throw new Error((await t.text()).trim() || 'Beacon could not read this database. Try again.');
const n = (await t.json()).tables || [];
databaseState.textContent = n.length ? `${n.length} ${1 === n.length ? 'table' : 'tables'} · read-only` : 'This database has no user tables.';
const a = n.map(e => {
const t = document.createElement('section');
const n = document.createElement('h3');
n.textContent = `${e.name} · ${(e.rows || []).length} rows shown`;
const a = document.createElement('div');
a.className = 'database-table-scroll';
const o = document.createElement('table');
const s = document.createElement('thead');
const r = document.createElement('tr');
(e.columns || []).forEach(e => {
const t = document.createElement('th');
t.scope = 'col', t.textContent = e, r.append(t);
}), s.append(r);
const i = document.createElement('tbody');
return (e.rows || []).forEach(e => {
const t = document.createElement('tr');
e.forEach(e => {
const n = document.createElement('td');
n.textContent = databaseCell(e), t.append(n);
}), i.append(t);
}), o.append(s, i), a.append(o), t.append(n, a), t;
});
databaseContent.replaceChildren(...a);
} catch (e) {
databaseState.textContent = e.message || 'Beacon could not read this database.';
}
}

function appCard(item, e) {
const t = document.createElement('article');
t.className = 'app-card', t.dataset.selected = String(e === selected), t.dataset.status = item.status || 'ready', t.dataset.hidden = String(Boolean(item.hidden));
const n = item.urls?.path || `/${encodeURIComponent(item.slug)}/`;
const ownURL = item.urls?.own || '';
const a = item.prefers_own_port && ownURL ? ownURL : n;
const o = document.createElement('a');
o.href = a, o.dataset.appLink = '';
const s = document.createElement('div');
if (s.className = 'app-icon', 'image' === item.icon_kind) {
const e = document.createElement('img');
e.src = item.icon, e.alt = '', s.append(e);
} else s.textContent = item.icon || initials(item.name || item.slug);
const r = document.createElement('h3');
r.textContent = item.name || item.slug;
const i = document.createElement('p');
'crashed' === item.status ? i.textContent = 'This app stopped after five starts. Its latest output is below.' : 'needs-runtime' === item.status ? i.textContent = `This app needs ${item.runtime || 'its runtime'} installed before it can open.` : 'stopped' === item.status ? i.textContent = 'This app starts when you open it.' : 'starting' === item.status ? i.textContent = 'This app is starting…' : i.textContent = item.description || item.heading || 'Ready to open on this device.';
const l = document.createElement('div');
if (l.className = 'card-meta', l.innerHTML = '<span class="online-dot"></span>', l.append(document.createTextNode([ item.type || 'static', item.status || 'ready', ...item.tags || [], formatSize(item.size), formatModified(item.mtime) ].filter(Boolean).join(' · '))), o.append(s, r, i), item.prefers_own_port && ownURL) {
const e = document.createElement('p');
e.className = 'own-port-note', e.textContent = 'This app expects to live at the root, so Beacon is serving it on its own port.', o.append(e);
}
if ('crashed' === item.status) {
const e = document.createElement('pre');
e.className = 'crash-preview', e.textContent = 'Loading the last 50 lines…', o.append(e), fetchLogs(item).then(t => {
e.textContent = lastLogLines(t.logs) || 'No error output was captured.';
}).catch(() => {
e.textContent = 'Logs are temporarily unavailable.';
});
}
o.append(l);
const c = document.createElement('button');
c.type = 'button', c.className = 'card-actions-toggle', c.textContent = '⋯', c.setAttribute('aria-label', `Actions for ${item.name || item.slug}`);
const d = openActionsSlug === item.slug;
c.setAttribute('aria-expanded', String(d));
const p = document.createElement('div');
p.className = 'card-actions', p.hidden = !d, t.dataset.actionsOpen = String(d);
const u = item.prefers_own_port && ownURL ? 'Open on its own port' : 'Open';
if (p.append(actionButton(u, 'open')), ownURL && !item.prefers_own_port && p.append(actionButton('Open on its own port', 'open-own')), item.prefers_own_port && ownURL && p.append(actionButton('Use the short URL anyway', 'open-path')), p.append(actionButton('Copy link', 'copy'), actionButton('Show QR', 'qr')), p.append(actionButton('Open folder', 'open-folder')), p.append(actionButton(item.pinned ? 'Unpin' : 'Pin to top', 'pin')), p.append(actionButton(item.hidden ? 'Unhide' : 'Hide from index', 'hide')), 'command' === item.type && (p.append(actionButton('View logs', 'logs')), 'starting' !== item.status && p.append(actionButton('Restart', 'restart'))), (item.databases || []).forEach(e => {
const t = actionButton(`Browse database · ${e}`, 'database');
t.dataset.file = e, p.append(t);
}), c.addEventListener('click', e => {
e.stopPropagation();
const n = p.hidden;
document.querySelectorAll('.card-actions').forEach(e => {
e.hidden = !0;
}), document.querySelectorAll('.card-actions-toggle').forEach(e => {
e.setAttribute('aria-expanded', 'false');
}), document.querySelectorAll('.app-card').forEach(e => {
e.dataset.actionsOpen = 'false';
}), openActionsSlug = n ? item.slug : '', p.hidden = !n, c.setAttribute('aria-expanded', String(n)), t.dataset.actionsOpen = String(n);
}), p.addEventListener('click', async e => {
const o = e.target.closest('[data-action]');
if (!o) return;
const s = new URL(a, window.location.href).href;
if ('open' === o.dataset.action && window.location.assign(s), 'open-own' === o.dataset.action && ownURL && window.location.assign(new URL(ownURL, window.location.href).href), 'open-path' === o.dataset.action && window.location.assign(new URL(n, window.location.href).href), 'copy' === o.dataset.action && copyText(s, o), 'qr' === o.dataset.action && showQR(s, item.name || item.slug), 'open-folder' === o.dataset.action) try {
await postSharing('/_beacon/api/open-folder', {
slug: item.slug
});
} catch (e) {
warningNotice.querySelector('p').textContent = e.message, warningNotice.hidden = !1;
}
'pin' === o.dataset.action && await updateAppSettings(item, {
pinned: !item.pinned
}), 'hide' === o.dataset.action && (item.hidden || window.confirm(`Hide ${item.name || item.slug} from the dashboard? You can show hidden apps again beside the app count.`)) && await updateAppSettings(item, {
hidden: !item.hidden
}), 'logs' === o.dataset.action && showLogs(item), 'restart' === o.dataset.action && await restartApp(item, o), 'database' === o.dataset.action && showDatabase(item, o.dataset.file), p.hidden = !0, c.setAttribute('aria-expanded', 'false'), t.dataset.actionsOpen = 'false', openActionsSlug = '';
}), t.append(o), 'crashed' === item.status) {
const e = actionButton('Restart', 'restart-visible');
e.className = 'card-restart', e.addEventListener('click', () => restartApp(item, e)), t.append(e);
}
if ('needs-runtime' === item.status) {
const e = (item.runtime || '').toLowerCase();
const n = actionButton('php' === e ? 'Install PHP from Add-ons' : `Get ${e || 'runtime'} install help`, 'runtime-help');
n.className = 'card-runtime', n.addEventListener('click', () => {
'php' === e ? setAddonsOpen(!0) : 'node' === e ? window.open('https://nodejs.org/en/download', '_blank', 'noopener') : 'python' === e ? window.open('https://www.python.org/downloads/', '_blank', 'noopener') : window.open('https://github.com/tanzir71/beacon#command-apps', '_blank', 'noopener');
}), t.append(n);
}
return t.append(c, p), t;
}

function render() {
if (renderHomeSites(), 'ready' !== appsState) return;
const e = search.value.trim().toLowerCase();
const t = apps.filter(item => item.hidden).length;
if (visible = apps.filter(item => (showHidden || !item.hidden) && (!e || [ item.name, item.description, item.title, item.heading, item.slug, ...item.tags || [] ].some(t => t?.toLowerCase().includes(e)))), visible.some(item => item.slug === openActionsSlug) || (openActionsSlug = ''), selected = Math.max(0, Math.min(selected, visible.length - 1)), grid.replaceChildren(...visible.map(appCard)), !visible.length && apps.length) {
const e = document.createElement('p');
e.textContent = text('noMatches'), grid.append(e);
}
grid.setAttribute('aria-busy', 'false'), empty.hidden = 0 !== apps.length, errorState.hidden = !0, hiddenAppsToggle.hidden = 0 === t, hiddenAppsToggle.textContent = showHidden ? 'Hide hidden apps' : `Show ${t} hidden`, hiddenAppsToggle.setAttribute('aria-pressed', String(showHidden));
const n = apps.length - (showHidden ? 0 : t);
count.textContent = `${n} ${text(1 === n ? 'site' : 'sitePlural')}`;
}

function sharingRow(item) {
const e = document.createElement('div');
e.className = 'sharing-row';
const t = document.createElement('div');
t.className = 'sharing-details';
const n = document.createElement('span');
if (n.className = 'sharing-name', n.textContent = {
loopback: 'This computer',
lan: 'Local network',
mdns: 'Easy local address',
'https-loopback': 'This computer · HTTPS',
'https-lan': 'Local network · HTTPS',
'https-mdns': 'Easy local address · HTTPS',
tailscale: 'Tailscale',
current: 'Current address'
}[item.kind] || item.kind, t.append(n), !item.url) {
const n = document.createElement('p');
if (n.textContent = item.message || 'This sharing option is not available yet.', t.append(n), 'tailscale' === item.kind && item.message?.toLowerCase().includes('not installed')) {
const e = document.createElement('a');
e.href = 'https://tailscale.com/download', e.target = '_blank', e.rel = 'noopener', e.textContent = 'Get Tailscale', t.append(e);
}
return e.append(t), e;
}
const a = document.createElement('a');
a.href = item.url, a.textContent = item.url, t.append(a);
const o = actionButton('Copy', 'copy');
const s = actionButton('QR', 'qr');
if (o.className = 'mini-button', s.className = 'mini-button', o.addEventListener('click', () => copyText(item.url, o)), s.addEventListener('click', () => showQR(item.url, 'Open Beacon')), e.append(t, o, s), 'tailscale' === item.kind) {
const t = item.url.startsWith('https://');
const n = actionButton(t ? 'Turn off tailnet HTTPS' : 'Use HTTPS anywhere', 'tailscale-serve');
n.className = 'mini-button wide-action', n.addEventListener('click', async () => {
n.disabled = !0;
try {
await postSharing('/_beacon/api/sharing/tailscale', {
enabled: !t
}), await reloadSharingState();
} catch (e) {
n.textContent = e.message, n.disabled = !1;
}
}), e.append(n);
}
return e;
}

function renderFunnelApps() {
if (!apps.length) return void (funnelApps.textContent = 'Add an app before creating a public link.');
const e = apps.filter(item => !item.hidden || activeFunnels.has(item.slug)).map(item => {
const e = activeFunnels.get(item.slug);
const t = document.createElement('div');
t.className = 'funnel-app-row';
const n = document.createElement('div');
n.className = 'funnel-app-details';
const a = document.createElement('strong');
a.textContent = `${item.name || item.slug}${item.hidden ? ' (hidden)' : ''}`;
const o = document.createElement('span');
o.textContent = e?.url || 'Not public', n.append(a, o);
const s = document.createElement('div');
if (s.className = 'funnel-app-actions', e?.url) {
const t = actionButton('Copy', 'copy-public');
t.className = 'mini-button', t.addEventListener('click', () => copyText(e.url, t));
const n = actionButton('QR', 'qr-public');
n.className = 'mini-button', n.addEventListener('click', () => showQR(e.url, `${item.name || item.slug} public link`));
const a = actionButton('Stop', 'funnel-stop');
a.className = 'mini-button', a.addEventListener('click', () => changeFunnel(item, !1)), s.append(t, n, a);
} else {
const e = actionButton('Share…', 'funnel-start');
e.className = 'mini-button', e.addEventListener('click', () => showFunnelConfirmation(item)), s.append(e);
}
return t.append(n, s), t;
});
funnelApps.replaceChildren(...e);
}

async function postSharing(e, t) {
if (csrfToken || await loadStatus(), !csrfToken) throw new Error('Refresh the dashboard and try again.');
const n = await apiFetch(e, {
method: 'POST',
headers: {
'Content-Type': 'application/json',
'X-Beacon-CSRF': csrfToken
},
body: JSON.stringify(t)
});
if (!n.ok) {
const e = (await n.text()).trim();
throw new Error(e || 'Beacon could not change this setting. Try again.');
}
return n;
}

function showFunnelConfirmation(item) {
currentFunnelApp = item, funnelSlug.textContent = item.slug, funnelConfirmation.value = '', funnelConfirm.disabled = !0, funnelState.textContent = '', document.querySelector('#funnel-title').textContent = `Share ${item.name || item.slug} publicly?`, 'function' == typeof funnelDialog.showModal ? funnelDialog.showModal() : funnelDialog.setAttribute('open', ''), funnelConfirmation.focus();
}

async function changeFunnel(item, e, t = '') {
try {
await postSharing(`/_beacon/api/sharing/funnel/${encodeURIComponent(item.slug)}`, {
enabled: e,
confirmation: t
}), await reloadSharingState(), e && funnelDialog.close();
} catch (t) {
e ? funnelState.textContent = t.message : (dismissedWarningText = '', warningNotice.querySelector('p').textContent = t.message, warningNotice.hidden = !1);
}
}

async function refreshSharing() {
const e = await apiFetch('/_beacon/api/urls');
if (!e.ok) throw new Error('Beacon could not load sharing addresses. Try again.');
const t = await e.json();
sharingURLs.replaceChildren(...t.map(sharingRow));
}

async function reloadSharingState() {
await Promise.all([ loadStatus(), refreshSharing() ]);
}

function renderLocalHTTPS(status = {}) {
localHTTPSToggle.textContent = status.enabled ? 'Turn off local HTTPS' : 'Enable local HTTPS', localHTTPSToggle.dataset.enabled = String(Boolean(status.enabled)), localTrustToggle.hidden = !status.root_available, localRootDownload.hidden = !status.root_available, localTrustToggle.textContent = status.trust_installed ? 'Remove local trust' : 'Trust on this computer', localTrustToggle.dataset.installed = String(Boolean(status.trust_installed)), status.warning ? localHTTPSState.textContent = status.warning : status.enabled ? localHTTPSState.textContent = `Local HTTPS is on at port ${status.port}. HTTP stays available.` : localHTTPSState.textContent = 'Local HTTPS is off. HTTP stays the default.';
}

function setSharingOpen(e) {
sharingPanel.hidden = !e, sharingToggle.setAttribute('aria-expanded', String(e)), e ? (setAddonsOpen(!1), sharingClose.focus()) : sharingPanel.contains(document.activeElement) && sharingToggle.focus();
}

function setAddonsOpen(e) {
addonsPanel.hidden = !e, addonsToggle.setAttribute('aria-expanded', String(e)), e || (window.clearTimeout(addonsRefreshTimer), addonsRefreshTimer = 0), e ? (setSharingOpen(!1), refreshAddons().catch(() => {
addonsList.textContent = 'Beacon could not load add-ons.';
}), addonsClose.focus()) : addonsPanel.contains(document.activeElement) && addonsToggle.focus();
}

function loadApps() {
return apiFetch('/_beacon/api/apps?include_hidden=1').then(e => {
if (!e.ok) throw new Error('Beacon could not load your apps. Try again.');
return e.json();
}).then(e => {
apps = e, appsState = 'ready', render(), renderFunnelApps();
}).catch(() => {
appsState = 'failed', apps = [], visible = [], grid.replaceChildren(), renderHomeSites(), grid.setAttribute('aria-busy', 'false'), count.textContent = 'Unavailable', empty.hidden = !0, errorState.hidden = !1;
});
}

sharingToggle.addEventListener('click', () => setSharingOpen(sharingPanel.hidden)), sharingClose.addEventListener('click', () => setSharingOpen(!1)), addonsToggle.addEventListener('click', () => setAddonsOpen(addonsPanel.hidden)), addonsClose.addEventListener('click', () => setAddonsOpen(!1)), warningDiagnose.addEventListener('click', () => window.location.assign('/_beacon/api/status')), warningDismiss.addEventListener('click', () => {
dismissedWarningText = warningNotice.querySelector('p').textContent, warningNotice.hidden = !0;
}), qrCopy.addEventListener('click', () => copyText(currentQRURL, qrCopy)), logRefresh.addEventListener('click', refreshLogs), localHTTPSToggle.addEventListener('click', async () => {
localHTTPSToggle.disabled = !0;
try {
await postSharing('/_beacon/api/https', {
enabled: 'true' !== localHTTPSToggle.dataset.enabled
}), await reloadSharingState();
} catch (e) {
localHTTPSState.textContent = e.message;
} finally {
localHTTPSToggle.disabled = !1;
}
}), localTrustToggle.addEventListener('click', async () => {
if ('true' !== localTrustToggle.dataset.installed || window.confirm('Stopping trust makes browsers on this computer warn about Beacon again. Local HTTPS, Beacon\'s certificate files, and your apps are unchanged.')) {
localTrustToggle.disabled = !0;
try {
await postSharing('/_beacon/api/trust', {
installed: 'true' !== localTrustToggle.dataset.installed
}), await loadStatus();
} catch (e) {
localHTTPSState.textContent = e.message;
} finally {
localTrustToggle.disabled = !1;
}
}
}), funnelConfirmation.addEventListener('input', () => {
funnelConfirm.disabled = !currentFunnelApp || funnelConfirmation.value !== currentFunnelApp.slug, funnelState.textContent = '';
}), funnelConfirm.addEventListener('click', async () => {
currentFunnelApp && (funnelConfirm.disabled = !0, funnelState.textContent = 'Creating the temporary public link…', await changeFunnel(currentFunnelApp, !0, funnelConfirmation.value), funnelDialog.open && (funnelConfirm.disabled = funnelConfirmation.value !== currentFunnelApp.slug));
}), funnelDialog.addEventListener('close', () => {
currentFunnelApp = null;
}), document.addEventListener('click', e => {
e.target.closest('.app-card') || (document.querySelectorAll('.card-actions').forEach(e => {
e.hidden = !0;
}), document.querySelectorAll('.card-actions-toggle').forEach(e => {
e.setAttribute('aria-expanded', 'false');
}), document.querySelectorAll('.app-card').forEach(e => {
e.dataset.actionsOpen = 'false';
}), openActionsSlug = '');
}), search.addEventListener('input', () => {
selected = 0, render();
}), search.addEventListener('keydown', e => {
if (visible.length && ('ArrowDown' !== e.key && 'ArrowUp' !== e.key || (e.preventDefault(), selected = (selected + ('ArrowDown' === e.key ? 1 : -1) + visible.length) % visible.length, render(), grid.children[selected]?.scrollIntoView({
block: 'nearest'
})), 'Enter' === e.key)) {
e.preventDefault();
const t = grid.children[selected]?.querySelector('[data-app-link]');
e.ctrlKey || e.metaKey ? window.open(t?.href, '_blank', 'noopener') : t?.click();
}
}), document.addEventListener('keydown', e => {
'/' !== e.key || e.ctrlKey || e.metaKey || e.altKey || e.target.closest('input, textarea, [contenteditable], dialog') || (e.preventDefault(), 'sites' !== activeArea && (history.pushState(null, '', '#sites'), switchArea()), search.focus()), 'Escape' === e.key && (setSharingOpen(!1), setAddonsOpen(!1));
}), hiddenAppsToggle.addEventListener('click', () => {
showHidden = !showHidden, selected = 0, render();
}), openAppsFolder.addEventListener('click', async () => {
try {
await postSharing('/_beacon/api/open-folder', {});
} catch (e) {
warningNotice.querySelector('p').textContent = e.message, warningNotice.hidden = !1;
}
}), rescanApps.addEventListener('click', async () => {
rescanApps.disabled = !0, rescanApps.textContent = 'Rescanning…';
try {
await postSharing('/_beacon/api/rescan', {}), await loadApps();
} catch (e) {
warningNotice.querySelector('p').textContent = e.message, warningNotice.hidden = !1;
} finally {
rescanApps.disabled = !1, rescanApps.textContent = 'Rescan apps';
}
});

let peopleSnapshot = null;

let peopleRenderKey = '';

let peopleFailed = !1;

let selectedPeer = '';

let conversationFailed = !1;

let sendingMessage = !1;

let domainTimer = 0;

let domainController;

let domainVersion = 0;

const conversations = new Map;

const drafts = new Map;

const peerInput = document.querySelector('#message-peer');

const messageBody = document.querySelector('#message-body');

const messageList = document.querySelector('#message-list');

const sendState = document.querySelector('#send-state');

function timestamp(e) {
const t = new Date(1e3 * Number(e));
return e > 0 && Number.isFinite(t.getTime()) ? t.toLocaleString('bn' === language ? 'bn-Latn' : 'en') : text('unknown');
}

function renderPeople() {
const e = JSON.stringify([ language, peopleSnapshot, peopleFailed ]);
if (e === peopleRenderKey) return;
peopleRenderKey = e, document.querySelector('#people-state').textContent = text(peopleFailed || (peopleSnapshot ? peopleSnapshot.people.length ? 'peopleLoaded' : 'peopleEmpty' : 'loading'));
const t = peopleSnapshot?.identity;
document.querySelector('#own-identity').hidden = !t?.public_key, document.querySelector('#identity-name').textContent = t?.name || '', document.querySelector('#identity-key').textContent = t?.public_key || '', document.querySelector('#identity-peer').textContent = t?.peer_id || '', document.querySelector('#people-list').replaceChildren(...(peopleSnapshot?.people || []).map(e => {
const t = document.createElement('article');
t.className = 'person-row';
const n = document.createElement('h2');
n.textContent = e.name || e.id;
const a = document.createElement('code');
a.textContent = e.id;
const o = document.createElement('p');
o.textContent = [ peopleFailed || e.legacy ? text('unknown') : `${e.reachable ? '●' : '○'} ${text(e.reachable ? 'reachable' : 'notReachable')}`, e.legacy ? text('legacyPeer') : e.transport, `${text('lastSeen')}: ${timestamp(e.last_seen)}`, e.peer_id ].filter(Boolean).join(' · ');
const s = actionButton(text('messageContact'), 'message-contact');
return s.className = 'mini-button', s.disabled = !!e.legacy, e.legacy && (s.title = text('legacyPeer')), s.addEventListener('click', () => {
chooseConversation(e.id), location.hash = 'messages';
}), t.append(n, a, o, s), t;
}));
}

function chooseConversation(e) {
selectedPeer && drafts.set(selectedPeer, messageBody.value), selectedPeer = e.trim(), peerInput.value = selectedPeer, messageBody.value = drafts.get(selectedPeer) || '', conversationFailed = !1, sendState.textContent = '', renderMessages();
}

function renderMessages() {
const e = conversations.get(selectedPeer);
document.querySelector('#conversation-state').textContent = text(selectedPeer ? conversationFailed || (e ? e.length ? 'messages' : 'noMessages' : 'loading') : 'chooseConversation'), document.querySelector('#message-compose').hidden = !e, document.querySelector('#message-send').disabled = sendingMessage;
const t = JSON.stringify([ language, selectedPeer, e ]);
if (messageList.dataset.snapshot === t) return;
messageList.dataset.snapshot = t;
const n = messageList.scrollHeight - messageList.scrollTop - messageList.clientHeight < 80;
messageList.replaceChildren(...(e || []).map(e => {
const t = document.createElement('article');
t.className = 'message-row';
const n = document.createElement('p');
n.className = 'message-body', n.textContent = e.body;
const a = document.createElement('p');
const status = e.status || 'unknown';
const o = 'delivered' === status ? '✓' : 'failed' === status ? '!' : '○';
return a.textContent = [ `${text('from')}: ${e.from}`, `${text('at')}: ${timestamp(e.created_at)}`, `${o} ${[ 'queued', 'delivered', 'failed' ].includes(status) ? text(status) : status}`, e.path ].filter(Boolean).join(' · '), t.append(n, a), t;
})), n && (messageList.scrollTop = messageList.scrollHeight);
}

async function pollDomain() {
window.clearTimeout(domainTimer), domainController?.abort();
const e = ++domainVersion;
if (document.hidden || ![ 'people', 'messages' ].includes(activeArea) || 'messages' === activeArea && !selectedPeer) return;
const t = activeArea;
const n = selectedPeer;
const a = new AbortController;
domainController = a;
const o = window.setTimeout(() => a.abort(), 8e3);
try {
const o = 'people' === t ? '/_beacon/api/people' : `/_beacon/api/messages?peer=${encodeURIComponent(n)}`;
const s = await apiFetch(o, {
signal: a.signal,
cache: 'no-store'
});
if (!s.ok) throw new Error(403 === s.status ? 'privateUnavailable' : 'unavailable');
const r = await s.json();
if (e !== domainVersion) return;
if ('people' === t) {
if (!r.available || !Array.isArray(r.people)) throw new Error('unavailable');
peopleSnapshot = r, peopleFailed = !1;
} else {
if (!Array.isArray(r.messages)) throw new Error('unavailable');
conversations.set(n, r.messages), conversationFailed = !1;
}
} catch (n) {
if (e !== domainVersion) return;
'people' === t ? peopleFailed = 'privateUnavailable' === n.message ? n.message : 'peopleFailed' : conversationFailed = 'privateUnavailable' === n.message ? n.message : 'messagesFailed';
} finally {
window.clearTimeout(o), e === domainVersion && ('people' === t ? renderPeople() : renderMessages(), domainTimer = window.setTimeout(pollDomain, 2e3));
}
}

async function loadStatus() {
const e = await apiFetch('/_beacon/api/status');
if (!e.ok) throw new Error('Beacon could not load its status. Try again.');
const status = await e.json();
if (lastStatus = status, renderLocalFacts(), csrfToken = status.csrf_token || csrfToken, activeFunnels = new Map((status.sharing?.public || []).map(e => [ e.slug, e ])), renderFunnelApps(), renderLocalHTTPS(status.https), apps.length && render(), status.network?.change) {
addressChangeWarning.querySelector('[data-old-lan-ip]').textContent = status.network.change.old_lan_ip, addressChangeWarning.querySelector('[data-new-lan-ip]').textContent = status.network.change.new_lan_ip, addressChangeWarning.hidden = !1;
const e = addressChangeWarning.querySelector('button');
e.dataset.bound || (e.dataset.bound = 'true', e.addEventListener('click', async () => {
(await apiFetch('/_beacon/api/network-change/dismiss', {
method: 'POST',
headers: {
'X-Beacon-CSRF': csrfToken
}
})).ok && (addressChangeWarning.hidden = !0);
}));
}
const t = (status.warnings || []).filter(e => e.startsWith('public_sharing_active:'));
const n = (status.warnings || []).filter(e => !e.startsWith('public_sharing_active:'));
if (publicSharingWarning.hidden = 0 === t.length, t.length && (publicSharingWarning.querySelector('p').textContent = t.map(e => e.replace('public_sharing_active:', 'Public sharing is active.')).join(' ')), n.length) {
const e = n.join(' ');
warningNotice.querySelector('p').textContent = e, warningNotice.hidden = e === dismissedWarningText;
} else warningNotice.hidden = !0, dismissedWarningText = '';
return status.update?.available ? (updateNotice.querySelector('p').textContent = `Beacon ${status.update.version} is available. Nothing is downloaded automatically.`, updateNotice.querySelector('a').href = status.update.url, updateNotice.hidden = !1) : updateNotice.hidden = !0, status;
}

document.addEventListener('visibilitychange', pollDomain), document.querySelector('#identity-copy').addEventListener('click', e => copyText(peopleSnapshot.identity.public_key, e.currentTarget)), document.querySelector('#conversation-form').addEventListener('submit', e => {
e.preventDefault(), chooseConversation(peerInput.value), pollDomain();
}), document.querySelector('#message-compose').addEventListener('submit', async e => {
e.preventDefault();
const t = selectedPeer;
const n = messageBody.value;
if (t && n.trim() && !sendingMessage) if ((new TextEncoder).encode(n).length > 32768) sendState.textContent = text('messageLimit'); else {
sendingMessage = !0, renderMessages(), sendState.textContent = text('sending');
try {
const e = await postSharing('/_beacon/api/messages', {
recipient: t,
body: n
});
const a = await e.json();
if (!a.id || 'string' != typeof a.body) throw new Error('invalid response');
const o = conversations.get(t) || [];
conversations.set(t, [ ...o.filter(item => item.id !== a.id), a ]), drafts.get(t) === n && drafts.delete(t), selectedPeer === t && (messageBody.value === n && (messageBody.value = ''), conversationFailed = !1, sendState.textContent = text('messageAccepted')), pollDomain();
} catch {
selectedPeer === t && (sendState.textContent = text('sendFailed'));
} finally {
sendingMessage = !1, renderMessages();
}
}
}), applyLanguage(), switchArea(), loadApps(), 'EventSource' in window && new EventSource('/_beacon/api/events').addEventListener('apps-changed', () => {
loadApps(), loadStatus().catch(() => {});
}), loadStatus().catch(() => {
lastStatus = null, renderLocalFacts();
}), refreshSharing().catch(() => {
sharingURLs.textContent = 'No verified address is available yet.';
});
