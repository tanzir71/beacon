// Private site controls load after entering Sites or finding existing gateways.
(() => {
  const root = '/_beacon/api/sites/peers';
  const section = document.createElement('section');section.id = 'peer-sites';section.className = 'surface';section.style.marginBottom = '24px';
  const title = document.createElement('h2'), help = document.createElement('p'), state = document.createElement('p');state.setAttribute('role','status');
  const form = document.createElement('form'), label = document.createElement('label'), select = document.createElement('select'), view = document.createElement('button');
  select.id = 'remote-site-peer';label.htmlFor = select.id;view.type = 'submit';view.className = 'mini-button';view.id = 'remote-site-browse';
  form.append(label,select,view);
  const catalogList = document.createElement('div'), more = document.createElement('button'), knownList = document.createElement('div');
  catalogList.id = 'remote-site-catalog';knownList.id = 'remote-sites-known';more.type = 'button';more.className = 'mini-button';more.hidden = true;
  section.append(title,help,form,state,catalogList,more,knownList);document.querySelector('.sites-toolbar').after(section);
  const home = document.createElement('section');home.id='home-remote-sites';home.className='surface';home.hidden=true;
  const homeTitle=document.createElement('h2'), homeList=document.createElement('div');homeTitle.id='home-remote-title';home.setAttribute('aria-labelledby',homeTitle.id);homeList.setAttribute('data-remote-list','');homeList.setAttribute('aria-live','polite');home.append(homeTitle,homeList);document.querySelector('#area-home').append(home);
  const catalogs = new Map();
  let words, known = [], shared = new Set(), sharedSignature = '', contactsSignature = '', selected = '', next = '', busy = false, timer, expiryTimer, controller, version = 0, browseVersion = 0, observed = 0, observedHere = 0;
  const pText = (key,...args) => (words?.[key] || key).replace(/\{(\d+)\}/g,(match,i) => i < args.length ? String(args[i]) : match);
  const validKey = value => /^[a-f0-9]{64}$/.test(value || '');
  function operator(){try{return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || '')}catch{return false}}
  function validSite(site){return validKey(site.peer) && typeof site.slug === 'string' && /^[a-z0-9][a-z0-9-]*$/.test(site.slug) && site.slug.length <= 512 && typeof site.name === 'string' && typeof site.live === 'boolean' && launcher(site) !== null;}
  function launcher(site) {
    try {
      const url = new URL(site.launcher_url), gateway = new URL(site.gateway_url), port = Number(url.port);
      if (url.protocol !== 'http:' || url.hostname !== '127.0.0.1' || port < 7400 || port > 7999 || url.username || url.password || url.pathname !== '/_beacon/launch' || url.search || url.hash || gateway.href !== url.origin+'/') return null;
      url.searchParams.set('lang', language);const theme = document.documentElement.dataset.beaconTheme;if (['light','dark'].includes(theme)) url.searchParams.set('theme',theme);
      return url;
    } catch {return null}
  }
  const serverNow = () => observed + 1 + (performance.now()-observedHere)/1000;
  const live = site => site.live === true && Number.isSafeInteger(site.expires_at) && site.expires_at > serverNow();
  async function checked(response){if(!response.ok) throw new Error((await response.text()).trim() || pText('peerUnavailable'));return response.json()}
  async function loadWords(){const locale=language;if(!catalogs.has(locale)){const response=await fetch(new URL(`i18n/sites/${locale}.json`,assetBase),{credentials:'omit',redirect:'error'});if(!response.ok)throw new Error(text('unavailable'));catalogs.set(locale,await response.json())}if(locale===language)words=catalogs.get(locale)}
  function lock(value){busy=value;select.disabled=view.disabled=more.disabled=value;for(const button of catalogList.querySelectorAll('button'))button.disabled=value;for(const button of document.querySelectorAll('[data-action="peer-share"]'))button.disabled=value || !operator()}
  function row(site,ready){
    const article=document.createElement('article'), details=document.createElement('div'), heading=document.createElement('h3'), meta=document.createElement('p');
    article.className='home-site';article.dataset.peer=site.peer;article.dataset.slug=site.slug;heading.textContent=site.name || site.slug;
    meta.textContent=[ready?pText('remoteLive'):pText('remoteOffline'),site.peer.slice(0,12)].join(' · ');details.append(heading,meta);article.append(details);
    const open=actionButton(ready?pText('remoteOpen'):pText('remoteCheck'),'remote-open');open.className='mini-button';open.addEventListener('click',()=>openSite(site.peer,site.slug));article.append(open);return article;
  }
  function renderKnown(){
    clearTimeout(expiryTimer);
    knownList.replaceChildren(...known.map(site=>row(site,live(site))));
    const current=known.filter(live);home.hidden=current.length===0;home.querySelector('h2').textContent=pText('remoteTitle');home.querySelector('[data-remote-list]').replaceChildren(...current.map(site=>row(site,true)));
    const expires=current.map(site=>site.expires_at-serverNow());if(expires.length && !document.hidden)expiryTimer=setTimeout(renderKnown,Math.max(1,Math.min(...expires)*1000));
  }
  async function openSite(peer,slug){
    if(busy || !operator())return;lock(true);state.textContent=pText('remoteChecking');
    try{const site=await checked(await postSharing(root+'/open',{peer,slug}));if(!validSite(site) || site.peer!==peer || site.slug!==slug || !site.live)throw new Error(pText('peerUnavailable'));location.assign(launcher(site).href)}
    catch(error){state.textContent=error.message;await refresh()}finally{lock(false)}
  }
  function renderCatalog(sites,append=false){
    if(!append)catalogList.replaceChildren();
    for(const site of sites){
      const article=document.createElement('article'), name=document.createElement('h3'), description=document.createElement('p'), open=actionButton(pText('remoteOpen'),'remote-open');
      article.className='home-site';article.dataset.slug=site.slug;name.textContent=site.name || site.slug;description.textContent=pText('remoteOffered');
      const details=document.createElement('div');details.append(name,description);open.className='mini-button';open.addEventListener('click',()=>openSite(selected,site.slug));article.append(details,open);catalogList.append(article);
    }
  }
  async function browse(peer,append=false){
    if(busy || !operator())return;if(!validKey(peer)){state.textContent=pText('remoteChoose');return}
    const current=++browseVersion;selected=peer;
    if(![...select.options].some(option=>option.value===peer)){const option=document.createElement('option');option.value=peer;option.textContent=peer.slice(0,16);select.append(option)}select.value=peer;
    lock(true);state.textContent=pText('remoteChecking');if(!append)catalogList.replaceChildren();
    try{
      const data=await checked(await postSharing(root+'/catalog',{peer,after:append?next:''}));if(current!==browseVersion)return;
      if(!Array.isArray(data.sites) || data.sites.length>32 || !data.sites.every(site=>typeof site.slug==='string' && /^[a-z0-9][a-z0-9-]*$/.test(site.slug) && typeof site.name==='string') || data.next && typeof data.next!=='string')throw new Error(pText('peerUnavailable'));
      next=data.next || '';more.hidden=!next;renderCatalog(data.sites,append);state.textContent=data.sites.length?pText('remoteOffered'):pText('remoteEmpty');
    }catch(error){if(current===browseVersion){catalogList.replaceChildren();more.hidden=true;state.textContent=error.message}}
    finally{if(current===browseVersion)lock(false)}
  }
  form.addEventListener('submit',event=>{event.preventDefault();browse(select.value)});more.addEventListener('click',()=>browse(selected,true));
  select.addEventListener('change',()=>{browseVersion++;selected=select.value;catalogList.replaceChildren();more.hidden=true;state.textContent=''});
  async function refresh(){
    clearTimeout(timer);controller?.abort();const current=++version;
    try{
      await loadWords();if(current!==version)return;
      section.hidden=activeArea!=='sites';title.textContent=pText('remoteTitle');help.textContent=pText('remoteHelp');label.textContent=pText('remotePeer');view.textContent=pText('remoteBrowse');more.textContent=pText('remoteMore');
      if(!operator()){state.textContent=pText('remoteOperator');known=[];renderKnown();return}
      if(document.hidden || !['home','sites'].includes(activeArea)){renderKnown();return}
      controller=new AbortController();const signal=controller.signal, requestedAt=performance.now();
      const requests=[apiFetch(root+'/remote',{cache:'no-store',signal}).then(checked)];
      if(activeArea==='sites')requests.push(apiFetch(root,{cache:'no-store',signal}).then(checked),apiFetch('/_beacon/api/contacts',{cache:'no-store',signal}).then(checked));
      const [data,grants,contacts]=await Promise.all(requests);if(current!==version)return;
      if(!Number.isSafeInteger(data.observed_at) || !Array.isArray(data.sites) || data.sites.length>256 || !data.sites.every(validSite))throw new Error(pText('peerUnavailable'));
      observed=data.observed_at;observedHere=requestedAt;known=data.sites;
      if(grants){
        if(!Array.isArray(grants.sites))throw new Error(pText('peerUnavailable'));
        shared=new Set(grants.sites.map(site=>site.slug));const signature=JSON.stringify([...shared]);if(signature!==sharedSignature){sharedSignature=signature;window.beaconSites?.render()}
      }
      if(contacts){
        if(!Array.isArray(contacts.contacts) || !contacts.contacts.every(contact=>validKey(contact.public_key)))throw new Error(pText('peerUnavailable'));
        const signature=JSON.stringify([language,contacts.contacts.map(c=>[c.public_key,c.name])]);if(signature!==contactsSignature){contactsSignature=signature;const blank=document.createElement('option');blank.value='';blank.textContent=pText('remoteChoose');select.replaceChildren(blank,...contacts.contacts.map(contact=>{const option=document.createElement('option');option.value=contact.public_key;option.textContent=contact.name || contact.public_key.slice(0,16);return option}));if(selected && ![...select.options].some(o=>o.value===selected)){const option=document.createElement('option');option.value=selected;option.textContent=selected.slice(0,16);select.append(option)}select.value=selected}
      }
      renderKnown();
    }catch(error){if(current===version && error.name!=='AbortError'){known=[];renderKnown();state.textContent=error.message}}
    finally{if(current===version && !document.hidden && ['home','sites'].includes(activeArea))timer=setTimeout(refresh,15000)}
  }
  async function toggleShare(item){
    if(busy || !operator())return;const stopping=shared.has(item.slug);if(!stopping && !window.confirm(pText('remoteConfirm',item.name || item.slug)))return;
    lock(true);try{await checked(await postSharing(root+(stopping?'/stop':'/share'),{slug:item.slug,...(stopping?{}:{confirmed:true})}));await refresh()}catch(error){state.textContent=error.message}finally{lock(false)}
  }
  function shareButton(item){const button=actionButton(pText(shared.has(item.slug)?'remoteUnshare':'remoteShare'),'peer-share');button.disabled=busy || !operator();return button}
  document.addEventListener('visibilitychange',refresh);
  new MutationObserver(refresh).observe(document.documentElement,{attributes:true,attributeFilter:['lang']});
  window.beaconPeerSites={refresh,browse,shareButton,toggleShare};
  refresh().then(()=>window.beaconSites?.render());
})();
