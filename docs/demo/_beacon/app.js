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

let e = preference('beacon.lang') || (navigator.language?.startsWith('bn') ? 'bn' : 'en');

'bn' !== e && (e = 'en');

let t = 'home';

let n = null;

const a = [ 'home', 'messages', 'people', 'sites', 'network', 'safety' ];

function text(t) {
return ('bn' === e ? BN : EN)[t] || EN[t] || t;
}

function applyLanguage() {
document.documentElement.lang = 'bn' === e ? 'bn-Latn' : 'en', document.querySelectorAll('[data-i18n]').forEach(e => {
e.textContent = text(e.dataset.i18n);
}), document.querySelector('#page-title').textContent = text(t), updateThemeLabel();
}

function updateThemeLabel() {
const e = document.documentElement.dataset.beaconTheme;
document.querySelector('#theme-toggle').textContent = text('dark' === e ? 'themeDark' : 'light' === e ? 'themeLight' : 'themeAuto');
}

const o = preference('beacon.theme');

function switchArea(e = !1) {
const n = location.hash.slice(1);
t = a.includes(n) ? n : 'home', setSharingOpen(!1), setAddonsOpen(!1), a.forEach(e => {
document.querySelector(`#area-${e}`).hidden = e !== t;
}), document.querySelectorAll('nav[aria-label="Application"] a').forEach(e => {
e.hash === `#${t}` ? e.setAttribute('aria-current', 'page') : e.removeAttribute('aria-current');
}), document.querySelector('#page-title').textContent = text(t), e && document.querySelector('#page-title').focus(), pollDomain();
}

function renderLocalFacts() {
const e = document.querySelector('#local-network-facts');
if (!n) return void (e.textContent = text('unavailable'));
const t = [ `HTTP: ${n.ports?.http || text('unknown')}` ];
n.network?.lan_ip && t.push(`LAN: ${n.network.lan_ip}`), n.https?.enabled && t.push(`HTTPS: ${n.https.port}`), e.textContent = t.join(' · ');
}

function renderHomeSites() {
const e = document.querySelector('#home-sites');
const t = 'failed' === Y;
const n = apps.filter(item => !item.hidden);
if (e.replaceChildren(), e.setAttribute('aria-busy', String('loading' === Y)), 'loading' !== Y) {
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

[ 'auto', 'dark', 'light' ].includes(o) && (document.documentElement.dataset.beaconTheme = o), window.addEventListener('hashchange', () => {
'#main' !== location.hash && switchArea(!0);
}), document.querySelector('#theme-toggle').addEventListener('click', () => {
const e = [ 'auto', 'dark', 'light' ];
const t = e[(e.indexOf(document.documentElement.dataset.beaconTheme) + 1) % e.length];
document.documentElement.dataset.beaconTheme = t, preference('beacon.theme', t), updateThemeLabel();
}), document.querySelector('#language-toggle').addEventListener('click', () => {
e = 'en' === e ? 'bn' : 'en', preference('beacon.lang', e), applyLanguage(), render(), renderLocalFacts(), renderPeople(), renderMessages();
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
te = '';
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

const s = document.querySelector('#app-search');

const r = document.querySelector('#app-grid');

const i = document.querySelector('#empty-state');

const c = document.querySelector('#error-state');

const l = document.querySelector('#app-count');

const d = document.querySelector('#sharing-toggle');

const u = document.querySelector('#sharing-panel');

const p = document.querySelector('#sharing-close');

const h = document.querySelector('#addons-toggle');

const m = document.querySelector('#addons-panel');

const g = document.querySelector('#addons-close');

const y = document.querySelector('#addons-list');

const f = document.querySelector('#sharing-urls');

const b = document.querySelector('#local-https-state');

const w = document.querySelector('#local-https-toggle');

const S = document.querySelector('#local-trust-toggle');

const v = document.querySelector('#local-root-download');

const k = document.querySelector('#qr-dialog');

const x = document.querySelector('#qr-image');

const C = document.querySelector('#qr-address');

const E = document.querySelector('#qr-copy');

const L = document.querySelector('#funnel-dialog');

const q = document.querySelector('#funnel-slug');

const T = document.querySelector('#funnel-confirmation');

const A = document.querySelector('#funnel-confirm');

const N = document.querySelector('#funnel-state');

const _ = document.querySelector('#port-warning');

const B = document.querySelector('#warning-diagnose');

const warningDismiss = document.querySelector('#warning-dismiss');

const $ = document.querySelector('#update-notice');

const P = document.querySelector('#public-sharing-warning');

const j = document.querySelector('#address-change-warning');

const R = document.querySelector('#log-dialog');

const F = document.querySelector('#log-title');

const M = document.querySelector('#log-state');

const O = document.querySelector('#log-output');

const U = document.querySelector('#log-refresh');

const H = document.querySelector('#database-dialog');

const I = document.querySelector('#database-title');

const D = document.querySelector('#database-state');

const K = document.querySelector('#database-content');

const Q = document.querySelector('#open-apps-folder');

const W = document.querySelector('#rescan-apps');

const J = document.querySelector('#hidden-apps-toggle');

const V = document.querySelector('#funnel-apps');

let apps = [];

let Y = 'loading';

let z = [];

let G = 0;

let X = '';

let Z = null;

let ee = null;

let te = '';

let ne = new Map;

let dismissedWarningText = '';

let ae = !1;

let oe = '';

let se = 0;

let re = !1;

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
_.querySelector('p').textContent = t.message, _.hidden = !1, e && (e.disabled = !1, e.textContent = 'Restart');
}
}

async function updateAppSettings(item, e) {
try {
await postSharing(`/_beacon/api/apps/${encodeURIComponent(item.slug)}/settings`, e), await loadApps();
} catch (e) {
_.querySelector('p').textContent = e.message, _.hidden = !1;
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
X = new URL(e, window.location.href).href, x.src = `/_beacon/api/qr?url=${encodeURIComponent(X)}`, C.textContent = X, document.querySelector('#qr-title').textContent = t, 'function' == typeof k.showModal ? k.showModal() : k.setAttribute('open', '');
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
y.replaceChildren(...t.map(addonCard));
const n = t.some(e => e.busy);
re && !n && await Promise.all([ loadApps(), loadStatus() ]), re = n, window.clearTimeout(se), se = 0, n && !m.hidden && (se = window.setTimeout(() => {
refreshAddons().catch(() => {
y.textContent = 'Beacon could not refresh add-on progress.';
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
Z && (M.textContent = 'Loading the latest output…', fetchLogs(Z).then(e => {
const t = 1 === e.attempts ? '1 start' : `${e.attempts || 0} starts`;
M.textContent = `${e.status || Z.status || 'ready'} · ${t}`, O.textContent = e.logs || 'This app has not written any output yet.';
}).catch(() => {
M.textContent = 'Beacon could not refresh these logs.', O.textContent = 'Try again in a moment.';
}));
}

function showLogs(item) {
Z = item, F.textContent = `${item.name || item.slug} logs`, M.textContent = 'Loading the latest output…', O.textContent = 'Loading…', 'function' == typeof R.showModal ? R.showModal() : R.setAttribute('open', ''), refreshLogs();
}

function databaseCell(e) {
return null === e ? 'NULL' : 'object' == typeof e ? JSON.stringify(e) : String(e);
}

async function showDatabase(item, e) {
I.textContent = `${e} · ${item.name || item.slug}`, D.textContent = 'Loading the first 100 rows from each table…', K.replaceChildren(), 'function' == typeof H.showModal ? H.showModal() : H.setAttribute('open', '');
try {
const t = await apiFetch(`/_beacon/api/databases/${encodeURIComponent(item.slug)}?file=${encodeURIComponent(e)}`);
if (!t.ok) throw new Error((await t.text()).trim() || 'Beacon could not read this database. Try again.');
const n = (await t.json()).tables || [];
D.textContent = n.length ? `${n.length} ${1 === n.length ? 'table' : 'tables'} · read-only` : 'This database has no user tables.';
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
K.replaceChildren(...a);
} catch (e) {
D.textContent = e.message || 'Beacon could not read this database.';
}
}

function appCard(item, e) {
const t = document.createElement('article');
t.className = 'app-card', t.dataset.selected = String(e === G), t.dataset.status = item.status || 'ready', t.dataset.hidden = String(Boolean(item.hidden));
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
const c = document.createElement('div');
if (c.className = 'card-meta', c.innerHTML = '<span class="online-dot"></span>', c.append(document.createTextNode([ item.type || 'static', item.status || 'ready', ...item.tags || [], formatSize(item.size), formatModified(item.mtime) ].filter(Boolean).join(' · '))), o.append(s, r, i), item.prefers_own_port && ownURL) {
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
o.append(c);
const l = document.createElement('button');
l.type = 'button', l.className = 'card-actions-toggle', l.textContent = '⋯', l.setAttribute('aria-label', `Actions for ${item.name || item.slug}`);
const d = oe === item.slug;
l.setAttribute('aria-expanded', String(d));
const u = document.createElement('div');
u.className = 'card-actions', u.hidden = !d, t.dataset.actionsOpen = String(d);
const p = item.prefers_own_port && ownURL ? 'Open on its own port' : 'Open';
if (u.append(actionButton(p, 'open')), ownURL && !item.prefers_own_port && u.append(actionButton('Open on its own port', 'open-own')), item.prefers_own_port && ownURL && u.append(actionButton('Use the short URL anyway', 'open-path')), u.append(actionButton('Copy link', 'copy'), actionButton('Show QR', 'qr')), u.append(actionButton('Open folder', 'open-folder')), u.append(actionButton(item.pinned ? 'Unpin' : 'Pin to top', 'pin')), u.append(actionButton(item.hidden ? 'Unhide' : 'Hide from index', 'hide')), 'command' === item.type && (u.append(actionButton('View logs', 'logs')), 'starting' !== item.status && u.append(actionButton('Restart', 'restart'))), (item.databases || []).forEach(e => {
const t = actionButton(`Browse database · ${e}`, 'database');
t.dataset.file = e, u.append(t);
}), l.addEventListener('click', e => {
e.stopPropagation();
const n = u.hidden;
document.querySelectorAll('.card-actions').forEach(e => {
e.hidden = !0;
}), document.querySelectorAll('.card-actions-toggle').forEach(e => {
e.setAttribute('aria-expanded', 'false');
}), document.querySelectorAll('.app-card').forEach(e => {
e.dataset.actionsOpen = 'false';
}), oe = n ? item.slug : '', u.hidden = !n, l.setAttribute('aria-expanded', String(n)), t.dataset.actionsOpen = String(n);
}), u.addEventListener('click', async e => {
const o = e.target.closest('[data-action]');
if (!o) return;
const s = new URL(a, window.location.href).href;
if ('open' === o.dataset.action && window.location.assign(s), 'open-own' === o.dataset.action && ownURL && window.location.assign(new URL(ownURL, window.location.href).href), 'open-path' === o.dataset.action && window.location.assign(new URL(n, window.location.href).href), 'copy' === o.dataset.action && copyText(s, o), 'qr' === o.dataset.action && showQR(s, item.name || item.slug), 'open-folder' === o.dataset.action) try {
await postSharing('/_beacon/api/open-folder', {
slug: item.slug
});
} catch (e) {
_.querySelector('p').textContent = e.message, _.hidden = !1;
}
'pin' === o.dataset.action && await updateAppSettings(item, {
pinned: !item.pinned
}), 'hide' === o.dataset.action && (item.hidden || window.confirm(`Hide ${item.name || item.slug} from the dashboard? You can show hidden apps again beside the app count.`)) && await updateAppSettings(item, {
hidden: !item.hidden
}), 'logs' === o.dataset.action && showLogs(item), 'restart' === o.dataset.action && await restartApp(item, o), 'database' === o.dataset.action && showDatabase(item, o.dataset.file), u.hidden = !0, l.setAttribute('aria-expanded', 'false'), t.dataset.actionsOpen = 'false', oe = '';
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
return t.append(l, u), t;
}

function render() {
if (renderHomeSites(), 'ready' !== Y) return;
const e = s.value.trim().toLowerCase();
const t = apps.filter(item => item.hidden).length;
if (z = apps.filter(item => (ae || !item.hidden) && (!e || [ item.name, item.description, item.title, item.heading, item.slug, ...item.tags || [] ].some(t => t?.toLowerCase().includes(e)))), z.some(item => item.slug === oe) || (oe = ''), G = Math.max(0, Math.min(G, z.length - 1)), r.replaceChildren(...z.map(appCard)), !z.length && apps.length) {
const e = document.createElement('p');
e.textContent = text('noMatches'), r.append(e);
}
r.setAttribute('aria-busy', 'false'), i.hidden = 0 !== apps.length, c.hidden = !0, J.hidden = 0 === t, J.textContent = ae ? 'Hide hidden apps' : `Show ${t} hidden`, J.setAttribute('aria-pressed', String(ae));
const n = apps.length - (ae ? 0 : t);
l.textContent = `${n} ${text(1 === n ? 'site' : 'sitePlural')}`;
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
if (!apps.length) return void (V.textContent = 'Add an app before creating a public link.');
const e = apps.filter(item => !item.hidden || ne.has(item.slug)).map(item => {
const e = ne.get(item.slug);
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
V.replaceChildren(...e);
}

async function postSharing(e, t) {
if (te || await loadStatus(), !te) throw new Error('Refresh the dashboard and try again.');
const n = await apiFetch(e, {
method: 'POST',
headers: {
'Content-Type': 'application/json',
'X-Beacon-CSRF': te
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
ee = item, q.textContent = item.slug, T.value = '', A.disabled = !0, N.textContent = '', document.querySelector('#funnel-title').textContent = `Share ${item.name || item.slug} publicly?`, 'function' == typeof L.showModal ? L.showModal() : L.setAttribute('open', ''), T.focus();
}

async function changeFunnel(item, e, t = '') {
try {
await postSharing(`/_beacon/api/sharing/funnel/${encodeURIComponent(item.slug)}`, {
enabled: e,
confirmation: t
}), await reloadSharingState(), e && L.close();
} catch (t) {
e ? N.textContent = t.message : (dismissedWarningText = '', _.querySelector('p').textContent = t.message, _.hidden = !1);
}
}

async function refreshSharing() {
const e = await apiFetch('/_beacon/api/urls');
if (!e.ok) throw new Error('Beacon could not load sharing addresses. Try again.');
const t = await e.json();
f.replaceChildren(...t.map(sharingRow));
}

async function reloadSharingState() {
await Promise.all([ loadStatus(), refreshSharing() ]);
}

function renderLocalHTTPS(status = {}) {
w.textContent = status.enabled ? 'Turn off local HTTPS' : 'Enable local HTTPS', w.dataset.enabled = String(Boolean(status.enabled)), S.hidden = !status.root_available, v.hidden = !status.root_available, S.textContent = status.trust_installed ? 'Remove local trust' : 'Trust on this computer', S.dataset.installed = String(Boolean(status.trust_installed)), status.warning ? b.textContent = status.warning : status.enabled ? b.textContent = `Local HTTPS is on at port ${status.port}. HTTP stays available.` : b.textContent = 'Local HTTPS is off. HTTP stays the default.';
}

function setSharingOpen(e) {
u.hidden = !e, d.setAttribute('aria-expanded', String(e)), e ? (setAddonsOpen(!1), p.focus()) : u.contains(document.activeElement) && d.focus();
}

function setAddonsOpen(e) {
m.hidden = !e, h.setAttribute('aria-expanded', String(e)), e || (window.clearTimeout(se), se = 0), e ? (setSharingOpen(!1), refreshAddons().catch(() => {
y.textContent = 'Beacon could not load add-ons.';
}), g.focus()) : m.contains(document.activeElement) && h.focus();
}

function loadApps() {
return apiFetch('/_beacon/api/apps?include_hidden=1').then(e => {
if (!e.ok) throw new Error('Beacon could not load your apps. Try again.');
return e.json();
}).then(e => {
apps = e, Y = 'ready', render(), renderFunnelApps();
}).catch(() => {
Y = 'failed', apps = [], z = [], r.replaceChildren(), renderHomeSites(), r.setAttribute('aria-busy', 'false'), l.textContent = 'Unavailable', i.hidden = !0, c.hidden = !1;
});
}

d.addEventListener('click', () => setSharingOpen(u.hidden)), p.addEventListener('click', () => setSharingOpen(!1)), h.addEventListener('click', () => setAddonsOpen(m.hidden)), g.addEventListener('click', () => setAddonsOpen(!1)), B.addEventListener('click', () => window.location.assign('/_beacon/api/status')), warningDismiss.addEventListener('click', () => {
dismissedWarningText = _.querySelector('p').textContent, _.hidden = !0;
}), E.addEventListener('click', () => copyText(X, E)), U.addEventListener('click', refreshLogs), w.addEventListener('click', async () => {
w.disabled = !0;
try {
await postSharing('/_beacon/api/https', {
enabled: 'true' !== w.dataset.enabled
}), await reloadSharingState();
} catch (e) {
b.textContent = e.message;
} finally {
w.disabled = !1;
}
}), S.addEventListener('click', async () => {
if ('true' !== S.dataset.installed || window.confirm('Stopping trust makes browsers on this computer warn about Beacon again. Local HTTPS, Beacon\'s certificate files, and your apps are unchanged.')) {
S.disabled = !0;
try {
await postSharing('/_beacon/api/trust', {
installed: 'true' !== S.dataset.installed
}), await loadStatus();
} catch (e) {
b.textContent = e.message;
} finally {
S.disabled = !1;
}
}
}), T.addEventListener('input', () => {
A.disabled = !ee || T.value !== ee.slug, N.textContent = '';
}), A.addEventListener('click', async () => {
ee && (A.disabled = !0, N.textContent = 'Creating the temporary public link…', await changeFunnel(ee, !0, T.value), L.open && (A.disabled = T.value !== ee.slug));
}), L.addEventListener('close', () => {
ee = null;
}), document.addEventListener('click', e => {
e.target.closest('.app-card') || (document.querySelectorAll('.card-actions').forEach(e => {
e.hidden = !0;
}), document.querySelectorAll('.card-actions-toggle').forEach(e => {
e.setAttribute('aria-expanded', 'false');
}), document.querySelectorAll('.app-card').forEach(e => {
e.dataset.actionsOpen = 'false';
}), oe = '');
}), s.addEventListener('input', () => {
G = 0, render();
}), s.addEventListener('keydown', e => {
if (z.length && ('ArrowDown' !== e.key && 'ArrowUp' !== e.key || (e.preventDefault(), G = (G + ('ArrowDown' === e.key ? 1 : -1) + z.length) % z.length, render(), r.children[G]?.scrollIntoView({
block: 'nearest'
})), 'Enter' === e.key)) {
e.preventDefault();
const t = r.children[G]?.querySelector('[data-app-link]');
e.ctrlKey || e.metaKey ? window.open(t?.href, '_blank', 'noopener') : t?.click();
}
}), document.addEventListener('keydown', e => {
'/' !== e.key || e.ctrlKey || e.metaKey || e.altKey || e.target.closest('input, textarea, [contenteditable], dialog') || (e.preventDefault(), 'sites' !== t && (history.pushState(null, '', '#sites'), switchArea()), s.focus()), 'Escape' === e.key && (setSharingOpen(!1), setAddonsOpen(!1));
}), J.addEventListener('click', () => {
ae = !ae, G = 0, render();
}), Q.addEventListener('click', async () => {
try {
await postSharing('/_beacon/api/open-folder', {});
} catch (e) {
_.querySelector('p').textContent = e.message, _.hidden = !1;
}
}), W.addEventListener('click', async () => {
W.disabled = !0, W.textContent = 'Rescanning…';
try {
await postSharing('/_beacon/api/rescan', {}), await loadApps();
} catch (e) {
_.querySelector('p').textContent = e.message, _.hidden = !1;
} finally {
W.disabled = !1, W.textContent = 'Rescan apps';
}
});

let ie = null;

let ce = '';

let le = !1;

let de = 0;

let ue = 0;

let pe = '';

function homePeerAge(e) {
const t = ie?.observed_at;
return !e || !Number.isSafeInteger(t) || t <= 0 || !Number.isSafeInteger(e.last_seen) || e.last_seen <= 0 || e.last_seen > t + 5 ? 1 / 0 : Math.max(0, t - e.last_seen) + (performance.now() - de) / 1e3;
}

function isHomePeer(e) {
return !!e && !le && !0 === ie?.discovery_available && !e.legacy && !0 === e.reachable && 'LAN' === e.transport && /^[a-f0-9]{64}$/i.test(e.id) && e.id !== ie.identity?.public_key && 'string' == typeof e.peer_id && e.peer_id.length > 0 && homePeerAge(e) < 60;
}

function renderHomeNetwork() {
if (window.clearTimeout(ue), 'home' !== t) return;
const n = document.querySelector('#home-network-peers');
const a = !le && !0 === ie?.discovery_available;
const o = a ? ie.people.filter(isHomePeer) : [];
const s = a ? ie.people.filter(e => isHomePeer(e) || e?.legacy && homePeerAge(e) < 60) : [];
const r = s.some(e => e.legacy);
const i = le || (ie ? a ? o.length ? 'peopleLoaded' : 'networkEmpty' : 'discoveryUnavailable' : 'loading');
const c = JSON.stringify([ e, i, o, r ]);
if (c !== pe) {
pe = c;
const e = n.contains(document.activeElement) ? document.activeElement.closest('[data-peer]')?.dataset.peer : null;
document.querySelector('#home-network-state').textContent = text(i), document.querySelector('#home-peer-count').textContent = a ? `${o.length} ${text('people')}` : '', document.querySelector('#home-legacy').hidden = !r, n.setAttribute('aria-busy', String(!ie && !le)), n.replaceChildren(...o.map(e => {
const t = document.createElement('article');
t.className = 'home-site home-peer', t.dataset.peer = e.id;
const n = document.createElement('span');
n.className = 'peer-mark', n.setAttribute('aria-hidden', 'true'), n.textContent = String(e.name || e.id).trim().split(/\s+/).slice(0, 2).map(e => e[0]).join('').toUpperCase();
const a = document.createElement('div');
const o = document.createElement('h3');
o.textContent = e.name || e.id;
const s = document.createElement('p');
s.textContent = `${text('lan')} · ${text('lastSeen')}: ${timestamp(e.last_seen)}`, a.append(o, s);
const r = actionButton(text('messageContact'), 'home-message');
return r.className = 'mini-button', r.setAttribute('aria-label', `${text('messageContact')} ${e.name || e.id}`), r.addEventListener('click', () => {
isHomePeer(e) ? (chooseConversation(e.id), location.hash = 'messages') : renderHomeNetwork();
}), t.append(n, a, r), t;
})), e && [ ...n.children ].find(t => t.dataset.peer === e)?.querySelector('button').focus({
preventScroll: !0
});
}
s.length && !document.hidden && (ue = window.setTimeout(renderHomeNetwork, Math.max(1, 1e3 * Math.min(...s.map(e => 60 - homePeerAge(e))))));
}

let he = '';

let me = !1;

let sendingMessage = !1;

let ge = 0;

let ye;

let fe = 0;

const be = new Map;

const we = new Map;

const Se = document.querySelector('#message-peer');

const ve = document.querySelector('#message-body');

const ke = document.querySelector('#message-list');

const xe = document.querySelector('#send-state');

function timestamp(t) {
const n = new Date(1e3 * Number(t));
return t > 0 && Number.isFinite(n.getTime()) ? n.toLocaleString('bn' === e ? 'bn-Latn' : 'en') : text('unknown');
}

function renderPeople() {
renderHomeNetwork();
const t = JSON.stringify([ e, ie?.people, ie?.identity, le ]);
if (t === ce) return;
ce = t, document.querySelector('#people-state').textContent = text(le || (ie ? ie.people.length ? 'peopleLoaded' : 'peopleEmpty' : 'loading'));
const n = ie?.identity;
document.querySelector('#own-identity').hidden = !n?.public_key, document.querySelector('#identity-name').textContent = n?.name || '', document.querySelector('#identity-key').textContent = n?.public_key || '', document.querySelector('#identity-peer').textContent = n?.peer_id || '', document.querySelector('#people-list').replaceChildren(...(ie?.people || []).map(e => {
const t = document.createElement('article');
t.className = 'person-row';
const n = document.createElement('h2');
n.textContent = e.name || e.id;
const a = document.createElement('code');
a.textContent = e.id;
const o = document.createElement('p');
o.textContent = [ le || e.legacy ? text('unknown') : `${e.reachable ? '●' : '○'} ${text(e.reachable ? 'reachable' : 'notReachable')}`, e.legacy ? text('legacyPeer') : e.transport, `${text('lastSeen')}: ${timestamp(e.last_seen)}`, e.peer_id ].filter(Boolean).join(' · ');
const s = actionButton(text('messageContact'), 'message-contact');
return s.className = 'mini-button', s.disabled = !!e.legacy, e.legacy && (s.title = text('legacyPeer')), s.addEventListener('click', () => {
chooseConversation(e.id), location.hash = 'messages';
}), t.append(n, a, o, s), t;
}));
}

function chooseConversation(e) {
he && we.set(he, ve.value), he = e.trim(), Se.value = he, ve.value = we.get(he) || '', me = !1, xe.textContent = '', renderMessages();
}

function renderMessages() {
const t = be.get(he);
document.querySelector('#conversation-state').textContent = text(he ? me || (t ? t.length ? 'messages' : 'noMessages' : 'loading') : 'chooseConversation'), document.querySelector('#message-compose').hidden = !t, document.querySelector('#message-send').disabled = sendingMessage;
const n = JSON.stringify([ e, he, t ]);
if (ke.dataset.snapshot === n) return;
ke.dataset.snapshot = n;
const a = ke.scrollHeight - ke.scrollTop - ke.clientHeight < 80;
ke.replaceChildren(...(t || []).map(e => {
const t = document.createElement('article');
t.className = 'message-row';
const n = document.createElement('p');
n.className = 'message-body', n.textContent = e.body;
const a = document.createElement('p');
const status = e.status || 'unknown';
const o = 'delivered' === status ? '✓' : 'failed' === status ? '!' : '○';
return a.textContent = [ `${text('from')}: ${e.from}`, `${text('at')}: ${timestamp(e.created_at)}`, `${o} ${[ 'queued', 'delivered', 'failed' ].includes(status) ? text(status) : status}`, e.path ].filter(Boolean).join(' · '), t.append(n, a), t;
})), a && (ke.scrollTop = ke.scrollHeight);
}

async function pollDomain() {
window.clearTimeout(ge), ye?.abort();
const e = ++fe;
if (window.clearTimeout(ue), renderHomeNetwork(), document.hidden || ![ 'home', 'people', 'messages' ].includes(t) || 'messages' === t && !he) return;
const n = 'messages' !== t;
const a = he;
const o = new AbortController;
ye = o;
const s = window.setTimeout(() => o.abort(), 8e3);
const r = performance.now();
try {
const t = n ? '/_beacon/api/people' : `/_beacon/api/messages?peer=${encodeURIComponent(a)}`;
const s = await apiFetch(t, {
signal: o.signal,
cache: 'no-store'
});
if (!s.ok) throw new Error(403 === s.status ? 'privateUnavailable' : 'unavailable');
const i = await s.json();
if (e !== fe) return;
if (n) {
if (!i.available || !Array.isArray(i.people) || !i.people.every(e => e && 'string' == typeof e.id) || 'boolean' != typeof i.discovery_available || !Number.isSafeInteger(i.observed_at) || i.observed_at <= 0) throw new Error('unavailable');
ie = i, de = r, le = !i.discovery_available && 'discoveryUnavailable';
} else {
if (!Array.isArray(i.messages)) throw new Error('unavailable');
be.set(a, i.messages), me = !1;
}
} catch (t) {
if (e !== fe) return;
n ? le = 'privateUnavailable' === t.message ? t.message : 'peopleFailed' : me = 'privateUnavailable' === t.message ? t.message : 'messagesFailed';
} finally {
window.clearTimeout(s), e === fe && (n ? renderPeople() : renderMessages(), ge = window.setTimeout(pollDomain, 2e3));
}
}

async function loadStatus() {
const e = await apiFetch('/_beacon/api/status');
if (!e.ok) throw new Error('Beacon could not load its status. Try again.');
const status = await e.json();
if (n = status, renderLocalFacts(), te = status.csrf_token || te, ne = new Map((status.sharing?.public || []).map(e => [ e.slug, e ])), renderFunnelApps(), renderLocalHTTPS(status.https), apps.length && render(), status.network?.change) {
j.querySelector('[data-old-lan-ip]').textContent = status.network.change.old_lan_ip, j.querySelector('[data-new-lan-ip]').textContent = status.network.change.new_lan_ip, j.hidden = !1;
const e = j.querySelector('button');
e.dataset.bound || (e.dataset.bound = 'true', e.addEventListener('click', async () => {
(await apiFetch('/_beacon/api/network-change/dismiss', {
method: 'POST',
headers: {
'X-Beacon-CSRF': te
}
})).ok && (j.hidden = !0);
}));
}
const t = (status.warnings || []).filter(e => e.startsWith('public_sharing_active:'));
const a = (status.warnings || []).filter(e => !e.startsWith('public_sharing_active:'));
if (P.hidden = 0 === t.length, t.length && (P.querySelector('p').textContent = t.map(e => e.replace('public_sharing_active:', 'Public sharing is active.')).join(' ')), a.length) {
const e = a.join(' ');
_.querySelector('p').textContent = e, _.hidden = e === dismissedWarningText;
} else _.hidden = !0, dismissedWarningText = '';
return status.update?.available ? ($.querySelector('p').textContent = `Beacon ${status.update.version} is available. Nothing is downloaded automatically.`, $.querySelector('a').href = status.update.url, $.hidden = !1) : $.hidden = !0, status;
}

document.addEventListener('visibilitychange', pollDomain), document.querySelector('#identity-copy').addEventListener('click', e => copyText(ie.identity.public_key, e.currentTarget)), document.querySelector('#conversation-form').addEventListener('submit', e => {
e.preventDefault(), chooseConversation(Se.value), pollDomain();
}), document.querySelector('#message-compose').addEventListener('submit', async e => {
e.preventDefault();
const t = he;
const n = ve.value;
if (t && n.trim() && !sendingMessage) if ((new TextEncoder).encode(n).length > 32768) xe.textContent = text('messageLimit'); else {
sendingMessage = !0, renderMessages(), xe.textContent = text('sending');
try {
const e = await postSharing('/_beacon/api/messages', {
recipient: t,
body: n
});
const a = await e.json();
if (!a.id || 'string' != typeof a.body) throw new Error('invalid response');
const o = be.get(t) || [];
be.set(t, [ ...o.filter(item => item.id !== a.id), a ]), we.get(t) === n && we.delete(t), he === t && (ve.value === n && (ve.value = ''), me = !1, xe.textContent = text('messageAccepted')), pollDomain();
} catch {
he === t && (xe.textContent = text('sendFailed'));
} finally {
sendingMessage = !1, renderMessages();
}
}
}), applyLanguage(), switchArea(), loadApps(), 'EventSource' in window && new EventSource('/_beacon/api/events').addEventListener('apps-changed', () => {
loadApps(), loadStatus().catch(() => {});
}), loadStatus().catch(() => {
n = null, renderLocalFacts();
}), refreshSharing().catch(() => {
f.textContent = 'No verified address is available yet.';
});
