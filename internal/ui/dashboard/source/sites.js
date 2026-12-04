function hostingInitials(name) {
  return name.split(/\s+/).filter(Boolean).slice(0, 2).map(part => part[0]).join('').toUpperCase();
}

let hostingPeersLoading;

// These addresses are exposed only as deliberate browser navigation. The helper
// returns a safe anchor, never a client endpoint or an automatically loaded asset.
function hostingManualGuide(topic, label) {
  const targets = { node: 'https://nodejs.org/en/download', python: 'https://www.python.org/downloads/', command: 'https://github.com/tanzir71/beacon#command-apps', tailscale: 'https://tailscale.com/download' };
  const anchor = document.createElement('a');
  anchor.href = Object.hasOwn(targets, topic) ? targets[topic] : targets.command;
  anchor.target = '_blank';
  anchor.rel = 'noopener noreferrer';
  anchor.textContent = label;
  return anchor;
}
function hostingLoadPeerSites(){
  if(!hostingPeersLoading)hostingPeersLoading=new Promise((resolve,reject)=>{const script=document.createElement('script');script.src=new URL('peer-sites.js',assetBase);script.onload=()=>window.beaconPeerSites?resolve():reject(new Error('unavailable'));script.onerror=()=>{hostingPeersLoading=undefined;script.remove();reject(new Error('unavailable'))};document.head.append(script)});
  return hostingPeersLoading.then(()=>window.beaconPeerSites.refresh());
}

function hostingFormatSize(bytes) {
  if (!Number.isFinite(bytes) || bytes < 1) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(bytes < 10 * 1024 * 1024 ? 1 : 0)} MB`;
}

function hostingFormatModified(milliseconds) {
  if (!milliseconds) return '';
  return new Intl.DateTimeFormat(text('dateLocale'), { numberingSystem: 'latn',
    dateStyle: 'medium'
  }).format(new Date(milliseconds));
}

async function hostingRestartApp(item, button) {
  if (button) {
    button.disabled = true;
    button.textContent = text('uiRestarting');
  }
  try {
    await postSharing(`/_beacon/api/apps/${encodeURIComponent(item.slug)}/restart`, {});
    await loadApps();
  } catch (error) {
    warningNotice.querySelector('p').textContent = error.message;
    warningNotice.hidden = false;
    if (button) {
      button.disabled = false;
      button.textContent = text('uiRestart');
    }
  }
}

async function hostingUpdateAppSettings(item, change) {
  try {
    await postSharing(`/_beacon/api/apps/${encodeURIComponent(item.slug)}/settings`, change);
    await loadApps();
  } catch (error) {
    warningNotice.querySelector('p').textContent = error.message;
    warningNotice.hidden = false;
  }
}

function hostingShowQR(targetURL, label = text('uiOpenThisAddress')) {
  currentQRURL = new URL(targetURL, window.location.href).href;
  qrImage.src = `/_beacon/api/qr?url=${encodeURIComponent(currentQRURL)}`;
  qrAddress.textContent = currentQRURL;
  document.querySelector('#qr-title').textContent = label;
  if (typeof qrDialog.showModal === 'function') qrDialog.showModal(); else qrDialog.setAttribute('open', '');
}

function hostingAddonCard(addon) {
  const card = document.createElement('section');
  card.className = 'addon-card';
  const heading = document.createElement('h3');
  heading.textContent = `${addon.title} ${addon.version || ''}`.trim();
  const description = document.createElement('p');
  description.textContent = addon.description || text('uiOptionalFilesBeaconNeedsToRunThis');
  const state = document.createElement('p');
  state.className = 'addon-state';
  if (addon.busy) state.textContent = addon.progress > 0 ? text('uiWorking0', addon.progress) : text('uiWorking'); else if (addon.message) state.textContent = addon.message; else if (addon.running) state.textContent = text('uiInstalledRunning'); else if (addon.installed) state.textContent = text('uiInstalledStopped'); else state.textContent = addon.available ? text('uiNotInstalled') : addon.message || text('uiNotAvailableOnThisComputer');
  const actions = document.createElement('div');
  actions.className = 'addon-actions';
  if (addon.available && !addon.installed) actions.append(actionButton(text('uiInstall'), 'install-addon'));
  if (addon.installed && addon.name !== 'php') actions.append(actionButton(addon.running ? text('uiStop') : text('uiStart'), addon.running ? 'stop-addon' : 'start-addon'));
  if (addon.installed && addon.name === 'php' && !addon.running) actions.append(actionButton(text('uiStart'), 'start-addon'));
  if (addon.installed) actions.append(actionButton(text('uiRemove'), 'remove-addon'));
  for (const button of actions.querySelectorAll('button')) {
    button.addEventListener('click', async () => {
      const action = button.dataset.action.replace('-addon', '');
      if (action === 'remove') {
        const warning = addon.name === 'php' ? text('uiRemovingThePHPPackDeletesTheDownloaded') : text('uiRemoving0DeletesTheDownloaded1Files', addon.title, addon.title);
        const confirmed = window.confirm(warning);
        if (!confirmed) return;
      }
      button.disabled = true;
      state.textContent = action === 'install' ? text('uiDownloadingAndVerifying') : text(action === 'start' ? 'uiStarting' : action === 'stop' ? 'uiStopping' : 'uiRemoving');
      try {
        await postSharing(`/_beacon/api/addons/${encodeURIComponent(addon.name)}`, {
          action: action
        });
        await hostingRefreshAddons();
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
    connection.title = text('uiClickToCopyTheAddressAppsUse');
    connection.addEventListener('click', () => copyText(addon.connection, connection));
    card.append(heading, description, state, connection, actions);
  } else {
    card.append(heading, description, state, actions);
  }
  return card;
}

async function hostingRefreshAddons() {
  const response = await apiFetch('/_beacon/api/addons');
  if (!response.ok) throw new Error((await response.text()).trim() || text('uiBeaconCouldNotLoadAddOnsTry'));
  const addons = await response.json();
  addonsList.replaceChildren(...addons.map(hostingAddonCard));
  const busy = addons.some(addon => addon.busy);
  if (addonsWereBusy && !busy) await Promise.all([ loadApps(), loadStatus() ]);
  addonsWereBusy = busy;
  window.clearTimeout(addonsRefreshTimer);
  addonsRefreshTimer = 0;
  if (busy && !addonsPanel.hidden) {
    addonsRefreshTimer = window.setTimeout(() => {
      hostingRefreshAddons().catch(() => {
        addonsList.textContent = text('uiBeaconCouldNotRefreshAddOnProgress');
      });
    }, 500);
  }
}

function hostingLastLogLines(logs, maximum = 50) {
  return String(logs || '').trimEnd().split(/\r?\n/).slice(-maximum).join('\n');
}

function hostingFetchLogs(item) {
  return apiFetch(`/_beacon/api/logs/${encodeURIComponent(item.slug)}`).then(response => {
    if (!response.ok) throw new Error(text('uiBeaconCouldNotLoadTheseLogsTry'));
    return response.json();
  });
}

function hostingRefreshLogs() {
  if (!currentLogApp) return;
  logState.textContent = text('uiLoadingTheLatestOutput');
  hostingFetchLogs(currentLogApp).then(snapshot => {
    const attempts = snapshot.attempts === 1 ? text('ui1Start') : text('ui0Starts', snapshot.attempts || 0);
    const status = snapshot.status || currentLogApp.status || 'ready';
    logState.textContent = `${text(['ready', 'running', 'stopped', 'starting', 'crashed', 'needs-runtime'].includes(status) ? status : 'unknown')} · ${attempts}`;
    logOutput.textContent = snapshot.logs || text('uiThisAppHasNotWrittenAnyOutput');
  }).catch(() => {
    logState.textContent = text('uiBeaconCouldNotRefreshTheseLogs');
    logOutput.textContent = text('uiTryAgainInAMoment');
  });
}

function hostingShowLogs(item) {
  currentLogApp = item;
  logTitle.textContent = text('ui0Logs', item.name || item.slug);
  logState.textContent = text('uiLoadingTheLatestOutput');
  logOutput.textContent = text('uiLoading');
  if (typeof logDialog.showModal === 'function') logDialog.showModal(); else logDialog.setAttribute('open', '');
  hostingRefreshLogs();
}

function hostingDatabaseCell(value) {
  if (value === null) return 'NULL';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

async function hostingShowDatabase(item, file) {
  databaseTitle.textContent = `${file} · ${item.name || item.slug}`;
  databaseState.textContent = text('uiLoadingTheFirst100RowsFromEach');
  databaseContent.replaceChildren();
  if (typeof databaseDialog.showModal === 'function') databaseDialog.showModal(); else databaseDialog.setAttribute('open', '');
  try {
    const response = await apiFetch(`/_beacon/api/databases/${encodeURIComponent(item.slug)}?file=${encodeURIComponent(file)}`);
    if (!response.ok) throw new Error((await response.text()).trim() || text('uiBeaconCouldNotReadThisDatabaseTry'));
    const snapshot = await response.json();
    const tables = snapshot.tables || [];
    databaseState.textContent = tables.length ? text('ui01ReadOnly', tables.length, tables.length === 1 ? text('uiTable') : text('uiTables')) : text('uiThisDatabaseHasNoUserTables');
    const sections = tables.map(table => {
      const section = document.createElement('section');
      const heading = document.createElement('h3');
      heading.textContent = text('ui01RowsShown', table.name, (table.rows || []).length);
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
          cell.textContent = hostingDatabaseCell(value);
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
    databaseState.textContent = error.message || text('uiBeaconCouldNotReadThisDatabase');
  }
}

function hostingAppCard(item, index) {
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
    icon.textContent = item.icon || hostingInitials(item.name || item.slug);
  }
  const name = document.createElement('h3');
  name.textContent = item.name || item.slug;
  name.dataset.hiddenLabel = text('uiHidden');
  const description = document.createElement('p');
  if (item.status === 'crashed') description.textContent = text('uiThisAppStoppedAfterFiveStartsIts'); else if (item.status === 'needs-runtime') description.textContent = text('uiThisAppNeeds0InstalledBeforeIt', item.runtime || text('uiItsRuntime')); else if (item.status === 'stopped') description.textContent = text('uiThisAppStartsWhenYouOpenIt'); else if (item.status === 'starting') description.textContent = text('uiThisAppIsStarting'); else description.textContent = item.description || item.heading || text('uiReadyToOpenOnThisDevice');
  const meta = document.createElement('div');
  meta.className = 'card-meta';
  meta.innerHTML = '<span class="online-dot"></span>';
  meta.append(document.createTextNode([ text(item.type === 'command' ? 'kindCommand' : item.type === 'php' ? 'kindPHP' : 'kindStatic'), text(['ready', 'running', 'stopped', 'starting', 'crashed', 'needs-runtime'].includes(item.status) ? item.status : 'unknown'), ...item.tags || [], hostingFormatSize(item.size), hostingFormatModified(item.mtime) ].filter(Boolean).join(' · ')));
  link.append(icon, name, description);
  if (item.prefers_own_port && ownURL) {
    const rescue = document.createElement('p');
    rescue.className = 'own-port-note';
    rescue.textContent = text('uiThisAppExpectsToLiveAtThe');
    link.append(rescue);
  }
  if (item.status === 'crashed') {
    const preview = document.createElement('pre');
    preview.className = 'crash-preview';
    preview.textContent = text('uiLoadingTheLast50Lines');
    link.append(preview);
    hostingFetchLogs(item).then(snapshot => {
      preview.textContent = hostingLastLogLines(snapshot.logs) || text('uiNoErrorOutputWasCaptured');
    }).catch(() => {
      preview.textContent = text('uiLogsAreTemporarilyUnavailable');
    });
  }
  link.append(meta);
  const toggle = document.createElement('button');
  toggle.type = 'button';
  toggle.className = 'card-actions-toggle';
  toggle.textContent = '⋯';
  toggle.setAttribute('aria-label', text('uiActionsFor0', item.name || item.slug));
  const actionsOpen = openActionsSlug === item.slug;
  toggle.setAttribute('aria-expanded', String(actionsOpen));
  const menu = document.createElement('div');
  menu.className = 'card-actions';
  menu.hidden = !actionsOpen;
  article.dataset.actionsOpen = String(actionsOpen);
  const openLabel = item.prefers_own_port && ownURL ? text('uiOpenOnItsOwnPort') : text('open');
  menu.append(actionButton(openLabel, 'open'));
  if (ownURL && !item.prefers_own_port) menu.append(actionButton(text('uiOpenOnItsOwnPort'), 'open-own'));
  if (item.prefers_own_port && ownURL) menu.append(actionButton(text('uiUseTheShortURLAnyway'), 'open-path'));
  menu.append(actionButton(text('uiCopyLink'), 'copy'), actionButton(text('uiShowQR'), 'qr'));
  menu.append(actionButton(text('uiOpenFolder'), 'open-folder'));
  menu.append(actionButton(item.pinned ? text('uiUnpin') : text('uiPinToTop'), 'pin'));
  menu.append(actionButton(item.hidden ? text('uiUnhide') : text('uiHideFromIndex'), 'hide'));
  if (window.beaconPeerSites) menu.append(window.beaconPeerSites.shareButton(item),window.beaconPeerSites.squareButton(item));
  if (item.type === 'command') {
    menu.append(actionButton(text('uiViewLogs'), 'logs'));
    if (item.status !== 'starting') menu.append(actionButton(text('uiRestart'), 'restart'));
  }
  (item.databases || []).forEach(file => {
    const browse = actionButton(text('uiBrowseDatabase0', file), 'database');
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
    if (button.dataset.action === 'qr') hostingShowQR(absoluteURL, item.name || item.slug);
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
    if (button.dataset.action === 'pin') await hostingUpdateAppSettings(item, {
      pinned: !item.pinned
    });
    if (button.dataset.action === 'hide') {
      const confirmed = item.hidden || window.confirm(text('uiHide0FromTheDashboardYouCan', item.name || item.slug));
      if (confirmed) await hostingUpdateAppSettings(item, {
        hidden: !item.hidden
      });
    }
    if (button.dataset.action === 'logs') hostingShowLogs(item);
    if (button.dataset.action === 'restart') await hostingRestartApp(item, button);
    if (button.dataset.action === 'database') hostingShowDatabase(item, button.dataset.file);
    if (button.dataset.action === 'peer-share') await window.beaconPeerSites?.toggleShare(item);
    if (button.dataset.action === 'square-share') window.beaconPeerSites?.showSquare(item);
    menu.hidden = true;
    toggle.setAttribute('aria-expanded', 'false');
    article.dataset.actionsOpen = 'false';
    openActionsSlug = '';
  });
  article.append(link);
  if (item.status === 'crashed') {
    const restart = actionButton(text('uiRestart'), 'restart-visible');
    restart.className = 'card-restart';
    restart.addEventListener('click', () => hostingRestartApp(item, restart));
    article.append(restart);
  }
  if (item.status === 'needs-runtime') {
    const runtime = (item.runtime || '').toLowerCase();
    const install = actionButton(runtime === 'php' ? text('uiInstallPHPFromAddOns') : text('uiGet0InstallHelp', runtime || text('uiRuntime')), 'runtime-help');
    install.className = 'card-runtime';
    install.addEventListener('click', () => {
      if (runtime === 'php') hostingSetAddonsOpen(true); else hostingManualGuide(runtime, text('uiGet0InstallHelp', runtime || text('uiRuntime'))).click();
    });
    article.append(install);
  }
  article.append(toggle, menu);
  return article;
}

function hostingRender() {
  renderHomeSites();
  if (appsState !== 'ready') return;
  const query = search.value.trim().toLowerCase();
  const hiddenCount = apps.filter(item => item.hidden).length;
  visible = apps.filter(item => (showHidden || !item.hidden) && (!query || [ item.name, item.description, item.title, item.heading, item.slug, ...item.tags || [] ].some(value => value?.toLowerCase().includes(query))));
  if (!visible.some(item => item.slug === openActionsSlug)) openActionsSlug = '';
  selected = Math.max(0, Math.min(selected, visible.length - 1));
  grid.replaceChildren(...visible.map(hostingAppCard));
  if (!visible.length && apps.length) {
    const message = document.createElement('p');
    message.textContent = text('noMatches');
    grid.append(message);
  }
  grid.setAttribute('aria-busy', 'false');
  empty.hidden = apps.length !== 0;
  errorState.hidden = true;
  hiddenAppsToggle.hidden = hiddenCount === 0;
  hiddenAppsToggle.textContent = showHidden ? text('uiHideHiddenApps') : text('uiShow0Hidden', hiddenCount);
  hiddenAppsToggle.setAttribute('aria-pressed', String(showHidden));
  const shownCount = apps.length - (showHidden ? 0 : hiddenCount);
  count.textContent = `${shownCount} ${text(shownCount === 1 ? 'site' : 'sitePlural')}`;
}

function hostingSharingRow(item) {
  const row = document.createElement('div');
  row.className = 'sharing-row';
  const labels = {
    loopback: text('uiThisComputer'),
    lan: text('lan'),
    mdns: text('uiEasyLocalAddress'),
    'https-loopback': text('uiThisComputerHTTPS'),
    'https-lan': text('uiLocalNetworkHTTPS'),
    'https-mdns': text('uiEasyLocalAddressHTTPS'),
    tailscale: text('tailscale'),
    current: text('uiCurrentAddress')
  };
  const details = document.createElement('div');
  details.className = 'sharing-details';
  const name = document.createElement('span');
  name.className = 'sharing-name';
  name.textContent = labels[item.kind] || item.kind;
  details.append(name);
  if (!item.url) {
    const message = document.createElement('p');
    message.textContent = item.message || text('uiThisSharingOptionIsNotAvailableYet');
    details.append(message);
    if (item.kind === 'tailscale' && item.state === 'NotInstalled') {
      const install = hostingManualGuide('tailscale', text('uiGetTailscale'));
      details.append(install);
    }
    row.append(details);
    return row;
  }
  const link = document.createElement('a');
  link.href = item.url;
  link.className = 'network-address';
  link.textContent = item.url;
  details.append(link);
  const copy = actionButton(text('uiCopy'), 'copy');
  const qr = actionButton(text('uiQR'), 'qr');
  copy.className = 'mini-button';
  qr.className = 'mini-button';
  copy.addEventListener('click', () => copyText(item.url, copy));
  qr.addEventListener('click', () => hostingShowQR(item.url, text('uiOpenBeacon')));
  row.append(details, copy, qr);
  if (item.kind === 'tailscale') {
    const secure = item.url.startsWith('https://');
    const toggle = actionButton(secure ? text('uiTurnOffTailnetHTTPS') : text('uiUseHTTPSAnywhere'), 'tailscale-serve');
    toggle.className = 'mini-button wide-action';
    toggle.addEventListener('click', async () => {
      toggle.disabled = true;
      try {
        await postSharing('/_beacon/api/sharing/tailscale', {
          enabled: !secure
        });
        await hostingReloadSharingState();
      } catch (error) {
        toggle.textContent = error.message;
        toggle.disabled = false;
      }
    });
    row.append(toggle);
  }
  return row;
}

function hostingRenderFunnelApps() {
  if (!apps.length) {
    funnelApps.textContent = text('uiAddAnAppBeforeCreatingAPublic');
    return;
  }
  const rows = apps.filter(item => !item.hidden || activeFunnels.has(item.slug)).map(item => {
    const active = activeFunnels.get(item.slug);
    const row = document.createElement('div');
    row.className = 'funnel-app-row';
    const details = document.createElement('div');
    details.className = 'funnel-app-details';
    const name = document.createElement('strong');
    name.textContent = `${item.name || item.slug}${item.hidden ? text('uiHidden') : ''}`;
    const state = document.createElement('span');
    if (active?.url) state.className = 'network-address';
    state.textContent = active?.url || text('uiNotPublic');
    details.append(name, state);
    const actions = document.createElement('div');
    actions.className = 'funnel-app-actions';
    if (active?.url) {
      const copy = actionButton(text('uiCopy'), 'copy-public');
      copy.className = 'mini-button';
      copy.addEventListener('click', () => copyText(active.url, copy));
      const qr = actionButton(text('uiQR'), 'qr-public');
      qr.className = 'mini-button';
      qr.addEventListener('click', () => hostingShowQR(active.url, text('ui0PublicLink', item.name || item.slug)));
      const stop = actionButton(text('uiStop'), 'funnel-stop');
      stop.className = 'mini-button';
      stop.addEventListener('click', () => hostingChangeFunnel(item, false));
      actions.append(copy, qr, stop);
    } else {
      const share = actionButton(text('uiShare'), 'funnel-start');
      share.className = 'mini-button';
      share.addEventListener('click', () => hostingShowFunnelConfirmation(item));
      actions.append(share);
    }
    row.append(details, actions);
    return row;
  });
  funnelApps.replaceChildren(...rows);
}

function hostingShowFunnelConfirmation(item) {
  currentFunnelApp = item;
  funnelSlug.textContent = item.slug;
  funnelConfirmation.value = '';
  funnelConfirm.disabled = true;
  funnelState.textContent = '';
  document.querySelector('#funnel-title').textContent = text('uiShare0Publicly', item.name || item.slug);
  if (typeof funnelDialog.showModal === 'function') funnelDialog.showModal(); else funnelDialog.setAttribute('open', '');
  funnelConfirmation.focus();
}

async function hostingChangeFunnel(item, enabled, confirmation = '') {
  try {
    await postSharing(`/_beacon/api/sharing/funnel/${encodeURIComponent(item.slug)}`, {
      enabled: enabled,
      confirmation: confirmation
    });
    await hostingReloadSharingState();
    if (enabled) funnelDialog.close();
  } catch (error) {
    if (enabled) funnelState.textContent = error.message; else {
      dismissedWarningText = '';
      warningNotice.querySelector('p').textContent = error.message;
      warningNotice.hidden = false;
    }
  }
}

async function hostingRefreshSharing() {
  const response = await apiFetch('/_beacon/api/urls');
  if (!response.ok) throw new Error(text('uiBeaconCouldNotLoadSharingAddressesTry'));
  const items = await response.json();
  const rows = items.map(hostingSharingRow);
  if (rows.length === sharingURLs.childNodes.length && rows.every((row, index) => row.isEqualNode(sharingURLs.childNodes[index]))) return;
  sharingURLs.replaceChildren(...rows);
}

async function hostingReloadSharingState() {
  await Promise.all([ loadStatus(), hostingRefreshSharing() ]);
}

function hostingRenderLocalHTTPS(status = {}) {
  localHTTPSToggle.textContent = status.enabled ? text('uiTurnOffLocalHTTPS') : text('uiEnableLocalHTTPS');
  localHTTPSToggle.dataset.enabled = String(Boolean(status.enabled));
  localTrustToggle.hidden = !status.root_available;
  localRootDownload.hidden = !status.root_available;
  localTrustToggle.textContent = status.trust_installed ? text('uiRemoveLocalTrust') : text('uiTrustOnThisComputer');
  localTrustToggle.dataset.installed = String(Boolean(status.trust_installed));
  if (status.warning) localHTTPSState.textContent = status.warning; else if (status.enabled) localHTTPSState.textContent = text('uiLocalHTTPSIsOnAtPort0', status.port); else localHTTPSState.textContent = text('uiLocalHTTPSIsOffHTTPStaysThe');
}

function hostingSetSharingOpen(open) {
  sharingPanel.hidden = !open;
  sharingToggle.setAttribute('aria-expanded', String(open));
  if (open) {
    hostingSetAddonsOpen(false);
    hostingRefreshSharing().catch(() => { sharingURLs.textContent = text('uiNoVerifiedAddressIsAvailableYet'); });
    sharingClose.focus();
  } else if (sharingPanel.contains(document.activeElement)) {
    sharingToggle.focus();
  }
}

function hostingSetAddonsOpen(open) {
  addonsPanel.hidden = !open;
  addonsToggle.setAttribute('aria-expanded', String(open));
  if (!open) {
    window.clearTimeout(addonsRefreshTimer);
    addonsRefreshTimer = 0;
  }
  if (open) {
    hostingSetSharingOpen(false);
    hostingRefreshAddons().catch(() => {
      addonsList.textContent = text('uiBeaconCouldNotLoadAddOns');
    });
    addonsClose.focus();
  } else if (addonsPanel.contains(document.activeElement)) {
    addonsToggle.focus();
  }
}
window.beaconSites = {loadPeerSites:hostingLoadPeerSites,initials:hostingInitials,formatSize:hostingFormatSize,formatModified:hostingFormatModified,restartApp:hostingRestartApp,updateAppSettings:hostingUpdateAppSettings,showQR:hostingShowQR,addonCard:hostingAddonCard,refreshAddons:hostingRefreshAddons,lastLogLines:hostingLastLogLines,fetchLogs:hostingFetchLogs,refreshLogs:hostingRefreshLogs,showLogs:hostingShowLogs,databaseCell:hostingDatabaseCell,showDatabase:hostingShowDatabase,appCard:hostingAppCard,render:hostingRender,sharingRow:hostingSharingRow,renderFunnelApps:hostingRenderFunnelApps,showFunnelConfirmation:hostingShowFunnelConfirmation,changeFunnel:hostingChangeFunnel,refreshSharing:hostingRefreshSharing,reloadSharingState:hostingReloadSharingState,renderLocalHTTPS:hostingRenderLocalHTTPS,setSharingOpen:hostingSetSharingOpen,setAddonsOpen:hostingSetAddonsOpen};
