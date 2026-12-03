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
  const copyState=document.createElement('p'),copyCancel=document.createElement('button');copyState.id='remote-copy-state';copyState.setAttribute('role','status');copyCancel.id='remote-copy-cancel';copyCancel.type='button';copyCancel.className='mini-button';copyCancel.hidden=true;
  section.append(title,help,form,state,catalogList,more,copyState,copyCancel,knownList);document.querySelector('.sites-toolbar').after(section);
  const home = document.createElement('section');home.id='home-remote-sites';home.className='surface';home.hidden=true;
  const homeTitle=document.createElement('h2'), homeList=document.createElement('div');homeTitle.id='home-remote-title';home.setAttribute('aria-labelledby',homeTitle.id);homeList.setAttribute('data-remote-list','');homeList.setAttribute('aria-live','polite');home.append(homeTitle,homeList);document.querySelector('#area-home').append(home);
  const catalogs = new Map();
  let words, known = [], kept={available:false,sites:[],pending:[]}, shared = new Set(), sharedSignature = '', contactsSignature = '', selected = '', next = '', busy = false, timer, expiryTimer, controller, version = 0, browseVersion = 0, observed = 0, observedHere = 0;
  let publicShares=[],publicCopies=[],publicScopes=[],publicAllowed=false,squareItem=null;
  let copyShares=new Map(),copyNext='';
  let pendingOpen=null,openingPending=false,openVersion=0;
  const copyMore=document.createElement('button');copyMore.type='button';copyMore.className='mini-button';copyMore.id='remote-copy-more';copyMore.hidden=true;more.after(copyMore);
  const squareDialog=document.createElement('dialog');squareDialog.id='site-square-dialog';
  const squareTitle=document.createElement('h2'),squareHelp=document.createElement('p'),squareForm=document.createElement('form'),squareLabel=document.createElement('label'),squareScope=document.createElement('select'),squareSubmit=document.createElement('button'),squareClose=document.createElement('button'),squareGrants=document.createElement('div'),squareNote=document.createElement('p');
  squareTitle.id='site-square-title';squareDialog.setAttribute('aria-labelledby',squareTitle.id);squareScope.id='site-square-scope';squareLabel.htmlFor=squareScope.id;squareScope.required=true;squareSubmit.type='submit';squareClose.type='button';squareSubmit.className=squareClose.className='mini-button';squareNote.setAttribute('role','status');squareForm.append(squareTitle,squareHelp,squareLabel,squareScope,squareSubmit,squareGrants,squareNote,squareClose);squareDialog.append(squareForm);document.body.append(squareDialog);
  squareScope.style.cssText='display:block;width:100%;padding:12px;margin:8px 0 16px;border:1px solid var(--text-secondary);border-radius:var(--radius-control);background:var(--bg-sunken);color:var(--text-primary);font:inherit';squareGrants.style.marginTop='24px';
  const pText = (key,...args) => (words?.[key] || key).replace(/\{(\d+)\}/g,(match,i) => i < args.length ? String(args[i]) : match);
  const validKey = value => /^[a-f0-9]{64}$/.test(value || '');
  function operator(){try{return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || '')}catch{return false}}
  function validSite(site){return validKey(site.peer) && typeof site.slug === 'string' && /^[a-z0-9][a-z0-9-]*$/.test(site.slug) && site.slug.length <= 512 && typeof site.name === 'string' && typeof site.live === 'boolean' && (!site.scope || /^(network|provider|area):[a-z0-9-]+$/.test(site.scope)&&validKey(site.listing)) && launcher(site) !== null;}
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
  const pair=site=>site.peer+'/'+site.slug+(site.scope?'/'+site.scope+'/'+site.listing:'');
  const saving=()=>kept.job && ['running','waiting','canceling'].includes(kept.job.state);
  const date=value=>new Intl.DateTimeFormat(text('dateLocale'),{numberingSystem:'latn',dateStyle:'medium',timeStyle:'short'}).format(new Date(value*1000));
  const validSaved=site=>validKey(site.id) && validKey(site.peer) && /^[a-z0-9][a-z0-9-]*$/.test(site.slug || '') && site.slug.length<=512 && typeof site.name==='string' && Number.isSafeInteger(site.as_of) && site.as_of>0 && typeof site.complete==='boolean';
  const validOffer=site=>validKey(site.id)&&validKey(site.signer)&&/^[a-z0-9][a-z0-9-]*$/.test(site.slug||'')&&site.slug.length<=512&&typeof site.name==='string'&&Number.isSafeInteger(site.as_of)&&site.as_of>0&&Number.isSafeInteger(site.bytes)&&site.bytes>=0&&/^[a-f0-9]{32}$/.test(site.nonce||'');
  function latestCopies(){const result=new Map();for(const site of kept.sites.filter(site=>site.complete)){const old=result.get(pair(site));if(!old || old.as_of<site.as_of || old.as_of===site.as_of && old.id<site.id)result.set(pair(site),site)}return result}
  async function mutateCopy(action,payload){if(busy || !operator())return;lock(true);try{await checked(await postSharing(root+'/'+action,payload));await refresh()}catch(error){state.textContent=error.message}finally{lock(false)}}
  function keepSite(peer,slug){if(!saving())return mutateCopy('keep',{peer,slug})}
  copyCancel.addEventListener('click',()=>{if(kept.job && saving())mutateCopy('cancel',{id:kept.job.id})});
  function keepButton(peer,slug){const button=actionButton(pText('savedKeep'),'keep-copy');button.className='mini-button';button.disabled=busy || !kept.available || !!saving();button.addEventListener('click',()=>keepSite(peer,slug));return button}
  async function checked(response){if(!response.ok) throw new Error((await response.text()).trim() || pText('peerUnavailable'));return response.json()}
  async function loadWords(){const locale=language;if(!catalogs.has(locale)){const response=await fetch(new URL(`i18n/sites/${locale}.json`,assetBase),{credentials:'omit',redirect:'error'});if(!response.ok)throw new Error(text('unavailable'));catalogs.set(locale,await response.json())}if(locale===language)words=catalogs.get(locale)}
  function lock(value){busy=value;select.disabled=view.disabled=more.disabled=copyMore.disabled=value;for(const button of catalogList.querySelectorAll('button'))button.disabled=value || button.dataset.action==='keep-copy' && (!kept.available || !!saving());for(const button of document.querySelectorAll('[data-action="peer-share"]'))button.disabled=value || !operator();if(words)renderKnown()}
  function row(site,ready,saved=false){
    const article=document.createElement('article'), details=document.createElement('div'), heading=document.createElement('h3'), meta=document.createElement('p');
    article.className='home-site';article.style.display='flex';article.style.flexWrap='wrap';article.dataset.peer=site.peer;article.dataset.slug=site.slug;heading.textContent=site.name || site.slug;
    details.style.cssText='flex:1 1 200px;min-width:0';
    meta.textContent=[saved?pText('savedAsOf')+' '+date(site.as_of):ready?pText('remoteLive'):pText('remoteOffline'),site.scope || '',site.peer.slice(0,12)].filter(Boolean).join(' · ');details.append(heading,meta);article.append(details);
    const actions=document.createElement('div');actions.style.display='flex';actions.style.flexWrap='wrap';actions.style.gap='8px';actions.style.flex='1 1 100%';
    const open=actionButton(saved?pText('savedOpen'):ready?pText('remoteOpen'):pText('remoteCheck'),'remote-open');open.className='mini-button';open.addEventListener('click',()=>site.scope?openSquare(site):openSite(site.peer,site.slug,saved));actions.append(open);
    const copy=latestCopies().get(pair(site));
    if(!saved && copy){const stored=actionButton(pText('savedOpen'),'open-copy');stored.className='mini-button';stored.addEventListener('click',()=>openSite(site.peer,site.slug,true));actions.append(stored)}
    else if(!saved && !site.scope && site.type==='static')actions.append(keepButton(site.peer,site.slug));
    if(saved || copy){const remove=actionButton(pText('savedRemove'),'forget-copy');remove.className='mini-button';remove.disabled=busy || !!saving();remove.addEventListener('click',()=>{if(window.confirm(pText('savedForgetConfirm')))mutateCopy('forget',{id:saved?site.id:copy.id})});actions.append(remove)}
    if(saved&&activeArea==='sites'){const shared=copyShares.has(site.id),share=actionButton(pText(shared?'copyStopSharing':'copyShare'),'share-copy');share.className='mini-button';share.disabled=busy;share.addEventListener('click',()=>{if(shared||window.confirm(pText('copyShareConfirm',site.name||site.slug)))mutateCopy(shared?'stop-copy':'share-copy',{id:site.id,...(shared?{}:{confirmed:true})})});actions.append(share);if(shared)meta.textContent+=' · '+pText('copySharing')}
    if(saved&&activeArea==='sites'){const button=actionButton(pText('squareCopyManage'),'square-copy-share');button.className='mini-button';button.disabled=busy;button.addEventListener('click',()=>showSquare({...site,savedCopy:true}));actions.append(button)}
    article.append(actions);return article;
  }
  function renderKnown(){
    clearTimeout(expiryTimer);
    const records=new Map();for(const site of known.filter(site=>!site.saved_id))records.set(pair(site),{site,ready:live(site),saved:false});
    for(const site of latestCopies().values()){const old=records.get(pair(site));if(!old?.ready)records.set(pair(site),{site,ready:true,saved:true})}
    const cards=[...records.values()];knownList.replaceChildren(...cards.map(item=>row(item.site,item.ready,item.saved)));
    for(const site of [...kept.sites.filter(site=>!site.complete),...kept.pending]){const article=document.createElement('article'),label=document.createElement('p'),resume=actionButton(pText('savedContinue'),'resume-copy'),remove=actionButton(pText('savedRemove'),'forget-copy');article.className='home-site';article.style.flexWrap='wrap';label.textContent=pText('savedInProgress')+' · '+(site.name || site.slug);resume.className=remove.className='mini-button';resume.disabled=remove.disabled=busy || !!saving();resume.addEventListener('click',()=>keepSite(site.peer,site.slug));remove.addEventListener('click',()=>{if(window.confirm(pText('savedForgetConfirm')))mutateCopy(site.complete===undefined?'discard':'forget',site.complete===undefined?{peer:site.peer,slug:site.slug}:{id:site.id})});article.append(label,resume,remove);knownList.append(article)}
    const current=cards.filter(item=>item.ready);home.hidden=current.length===0;home.querySelector('h2').textContent=pText('remoteTitle');home.querySelector('[data-remote-list]').replaceChildren(...current.map(item=>row(item.site,true,item.saved)));
    const expires=cards.filter(item=>item.ready && !item.saved).map(item=>item.site.expires_at-serverNow());if(expires.length && !document.hidden)expiryTimer=setTimeout(renderKnown,Math.max(1,Math.min(...expires)*1000));
    const job=kept.job;copyCancel.hidden=!saving();copyCancel.disabled=busy || job?.state==='canceling';copyCancel.textContent=pText('savedCancel');copyState.textContent=!job?'':pText(job.state==='completed'?'savedComplete':job.state==='failed'?(job.automatic?'savedFallbackUnavailable':'savedFailed'):job.state==='canceled'?'savedCanceled':job.state==='canceling'?'savedWorking':job.phase==='search'?'savedSearching':job.state==='waiting'?'savedWaiting':job.phase==='capture'?'savedCapture':job.phase==='verifying'?'savedVerifying':job.total?'savedProgress':'savedWorking',job.done,job.total);
  }
  function watchOpen(job){if(!job||!/^[a-f0-9]{32}$/.test(job.id||'')||job.automatic!==true||!validKey(job.peer)||typeof job.slug!=='string'||!/^[a-z0-9][a-z0-9-]*$/.test(job.slug))throw new Error(pText('savedInvalid'));openVersion++;pendingOpen={id:job.id,peer:job.peer,slug:job.slug};state.textContent=pText('savedSearching');refresh()}
  async function finishPendingOpen(){
    if(!pendingOpen||openingPending||busy||document.hidden||!['home','sites'].includes(activeArea))return;
    const requested=pendingOpen,job=kept.job,version=openVersion;if(!job||job.id!==requested.id||job.peer!==requested.peer||job.slug!==requested.slug){pendingOpen=null;return}
    if(['failed','canceled'].includes(job.state)){pendingOpen=null;state.textContent=pText(job.state==='failed'?'savedFallbackUnavailable':'savedFallbackCanceled');return}
    if(job.state!=='completed')return;
    pendingOpen=null;openingPending=true;
    try{const site=await checked(await postSharing(root+'/open-copy',{peer:requested.peer,slug:requested.slug}));if(!validSite(site)||!site.saved||site.live||site.peer!==requested.peer||site.slug!==requested.slug)throw new Error(pText('savedInvalid'));if(version===openVersion&&!document.hidden&&['home','sites'].includes(activeArea))location.assign(launcher(site).href)}catch(error){state.textContent=error.message}finally{openingPending=false}
  }
  async function openSite(peer,slug,copy=false){
    if(busy || !operator())return;pendingOpen=null;openVersion++;lock(true);state.textContent=pText('remoteChecking');
    try{const response=await postSharing(root+(copy?'/open-copy':'/open'),{peer,slug}),site=await checked(response);if(response.status===202&&!copy){if(site.peer!==peer||site.slug!==slug)throw new Error(pText('savedInvalid'));watchOpen(site);return}if(!validSite(site) || site.peer!==peer || site.slug!==slug || !(site.live || site.saved && validKey(site.saved_id) && Number.isSafeInteger(site.saved_at) && site.saved_at>0))throw new Error(pText('peerUnavailable'));location.assign(launcher(site).href)}
    catch(error){state.textContent=error.message;await refresh()}finally{lock(false)}
  }
  async function openSquare(listing){
    if(busy || !operator())return;lock(true);state.textContent=pText('remoteChecking');
    try{const response=await postSharing('/_beacon/api/squares/open-site',{id:listing.listing}),site=await checked(response);if(response.status===202){if(site.peer!==listing.peer||site.slug!==listing.slug)throw new Error(pText('savedInvalid'));watchOpen(site);return}if(!validSite(site)||!(site.live||site.saved&&validKey(site.saved_id)&&site.saved_at>0)||site.scope!==listing.scope||site.listing!==listing.listing||site.peer!==listing.peer)throw new Error(pText('peerUnavailable'));location.assign(launcher(site).href)}catch(error){state.textContent=error.message;await refresh()}finally{lock(false)}
  }
  function renderCatalog(sites,append=false){
    if(!append)catalogList.replaceChildren();
    for(const site of sites){
      const article=document.createElement('article'), name=document.createElement('h3'), description=document.createElement('p'), open=actionButton(pText('remoteOpen'),'remote-open');
      article.className='home-site';article.dataset.slug=site.slug;name.textContent=site.name || site.slug;description.textContent=pText('remoteOffered');
      const details=document.createElement('div');details.append(name,description);open.className='mini-button';open.addEventListener('click',()=>openSite(selected,site.slug));article.style.flexWrap='wrap';article.append(details,open);if(site.type==='static')article.append(keepButton(selected,site.slug));catalogList.append(article);
    }
  }
  function renderOffers(copies,append=false){
    if(!append)for(const element of catalogList.querySelectorAll('[data-copy-offer]'))element.remove();
    for(const copy of copies){const article=document.createElement('article'),details=document.createElement('div'),name=document.createElement('h3'),description=document.createElement('p'),keep=actionButton(pText('savedKeep'),'keep-copy');article.className='home-site';article.dataset.copyOffer=copy.id;article.style.flexWrap='wrap';name.textContent=copy.name||copy.slug;description.textContent=pText('copyOffered',date(copy.as_of),copy.signer.slice(0,12));details.append(name,description);keep.className='mini-button';keep.disabled=busy||!kept.available||!!saving();keep.addEventListener('click',()=>mutateCopy('keep-copy',{provider:selected,id:copy.id}));article.append(details,keep);catalogList.append(article)}
  }
  function copyPage(data){if(!data||!Array.isArray(data.copies)||data.copies.length>32||!data.copies.every(validOffer)||data.next&&!validKey(data.next))throw new Error(pText('savedInvalid'));return data}
  async function browseCopies(){if(busy||!operator()||!selected||!copyNext)return;lock(true);try{const data=copyPage(await checked(await postSharing(root+'/remote-copies',{provider:selected,after:copyNext})));copyNext=data.next||'';copyMore.hidden=!copyNext;renderOffers(data.copies,true)}catch(error){state.textContent=error.message}finally{lock(false)}}
  copyMore.addEventListener('click',browseCopies);
  async function browse(peer,append=false){
    if(busy || !operator())return;if(!validKey(peer)){state.textContent=pText('remoteChoose');return}
    const current=++browseVersion;selected=peer;
    if(![...select.options].some(option=>option.value===peer)){const option=document.createElement('option');option.value=peer;option.textContent=peer.slice(0,16);select.append(option)}select.value=peer;
    lock(true);state.textContent=pText('remoteChecking');if(!append){catalogList.replaceChildren();copyNext='';copyMore.hidden=true}
    try{
      const results=await Promise.allSettled([postSharing(root+'/catalog',{peer,after:append?next:''}).then(checked),...append?[]:[postSharing(root+'/remote-copies',{provider:peer,after:''}).then(checked).then(copyPage)]]);if(current!==browseVersion)return;
      const data=results[0].status==='fulfilled'?results[0].value:{sites:[]};const saved=results[1]?.status==='fulfilled'?results[1].value:null;if(results[0].status==='rejected'&&!saved)throw results[0].reason;
      if(!Array.isArray(data.sites) || data.sites.length>32 || !data.sites.every(site=>typeof site.slug==='string' && /^[a-z0-9][a-z0-9-]*$/.test(site.slug) && typeof site.name==='string') || data.next && typeof data.next!=='string')throw new Error(pText('peerUnavailable'));
      next=data.next || '';more.hidden=!next;renderCatalog(data.sites,append);state.textContent=data.sites.length?pText('remoteOffered'):pText('remoteEmpty');
      if(saved){copyNext=saved.next||'';copyMore.hidden=!copyNext;copyMore.textContent=pText('copyMore');renderOffers(saved.copies);if(saved.copies.length)state.textContent=pText('copyBrowseHelp')}
    }catch(error){if(current===browseVersion){catalogList.replaceChildren();more.hidden=copyMore.hidden=true;state.textContent=error.message}}
    finally{if(current===browseVersion)lock(false)}
  }
  form.addEventListener('submit',event=>{event.preventDefault();browse(select.value)});more.addEventListener('click',()=>browse(selected,true));
  select.addEventListener('change',()=>{browseVersion++;selected=select.value;catalogList.replaceChildren();more.hidden=copyMore.hidden=true;copyNext='';state.textContent=''});
  async function refresh(){
    clearTimeout(timer);controller?.abort();const current=++version;
    try{
      await loadWords();if(current!==version)return;
      section.hidden=activeArea!=='sites';title.textContent=pText('remoteTitle');help.textContent=pText('remoteHelp');label.textContent=pText('remotePeer');view.textContent=pText('remoteBrowse');more.textContent=pText('remoteMore');
      if(!operator()){state.textContent=pText('remoteOperator');known=[];kept={available:false,sites:[],pending:[]};renderKnown();return}
      if(document.hidden || !['home','sites'].includes(activeArea)){renderKnown();return}
      controller=new AbortController();const signal=controller.signal, requestedAt=performance.now();
      const requests=[apiFetch(root+'/remote',{cache:'no-store',signal}).then(checked),apiFetch(root+'/saved',{cache:'no-store',signal}).then(checked)];
      if(activeArea==='sites')requests.push(apiFetch(root,{cache:'no-store',signal}).then(checked),apiFetch('/_beacon/api/contacts',{cache:'no-store',signal}).then(checked),apiFetch(root+'/squares',{cache:'no-store',signal}).then(checked).catch(()=>null),apiFetch('/_beacon/api/squares',{cache:'no-store',signal}).then(checked).catch(()=>null),apiFetch(root+'/shared-copies',{cache:'no-store',signal}).then(checked).catch(()=>({copies:[]})),apiFetch(root+'/square-copies',{cache:'no-store',signal}).then(checked).catch(()=>({copies:[]})));
      const [data,copies,grants,contacts,publicGrants,squares,distributed,squareCopies]=await Promise.all(requests);if(current!==version)return;
      if(squareCopies){if(!Array.isArray(squareCopies.copies)||squareCopies.copies.length>256||!squareCopies.copies.every(copy=>validKey(copy.id)&&validKey(copy.signer)&&validKey(copy.post_id)&&typeof copy.scope==='string'))throw new Error(pText('savedInvalid'));publicCopies=squareCopies.copies}
      if(distributed){if(!Array.isArray(distributed.copies)||distributed.copies.length>256||!distributed.copies.every(validOffer))throw new Error(pText('savedInvalid'));copyShares=new Map(distributed.copies.map(copy=>[copy.id,copy]))}
      if(publicGrants && squares){if(!Array.isArray(publicGrants.sites)||publicGrants.sites.length>256||!publicGrants.sites.every(site=>validKey(site.post_id)&&typeof site.slug==='string'&&typeof site.scope==='string')||!Array.isArray(squares.scopes)||squares.scopes.length>8||!squares.scopes.every(scope=>/^(network|provider|area):[a-z0-9-]+$/.test(scope)))throw new Error(pText('peerUnavailable'));publicShares=publicGrants.sites;publicScopes=squares.scopes;publicAllowed=squares.enabled&&squares.allowed&&squares.available;if(squareDialog.open)renderSquare()}
      else if(activeArea==='sites'){publicShares=[];publicScopes=[];publicAllowed=false;if(squareDialog.open){renderSquare();squareNote.textContent=pText('peerUnavailable')}}
      if(!Number.isSafeInteger(data.observed_at) || !Array.isArray(data.sites) || data.sites.length>256 || !data.sites.every(validSite))throw new Error(pText('peerUnavailable'));
      observed=data.observed_at;observedHere=requestedAt;known=data.sites;
      if(typeof copies.available!=='boolean' || !Array.isArray(copies.sites) || copies.sites.length>256 || !copies.sites.every(validSaved) || !Array.isArray(copies.pending) || copies.pending.length>256 || !copies.pending.every(site=>validKey(site.peer) && validKey(site.id) && /^[a-z0-9][a-z0-9-]*$/.test(site.slug || '') && Number.isSafeInteger(site.received) && Number.isSafeInteger(site.total) && site.received>=0 && site.received<=site.total) || copies.job && (!/^[a-f0-9]{32}$/.test(copies.job.id) || !['running','waiting','canceling','completed','failed','canceled'].includes(copies.job.state) || !Number.isSafeInteger(copies.job.done) || !Number.isSafeInteger(copies.job.total) || copies.job.done<0 || copies.job.total<copies.job.done))throw new Error(pText('savedInvalid'));kept=copies;
      for(const button of catalogList.querySelectorAll('[data-action="keep-copy"]'))button.disabled=busy || !kept.available || !!saving();
      if(grants){
        if(!Array.isArray(grants.sites))throw new Error(pText('peerUnavailable'));
        shared=new Set(grants.sites.map(site=>site.slug));const signature=JSON.stringify([...shared]);if(signature!==sharedSignature){sharedSignature=signature;window.beaconSites?.render()}
      }
      if(contacts){
        if(!Array.isArray(contacts.contacts) || !contacts.contacts.every(contact=>validKey(contact.public_key)))throw new Error(pText('peerUnavailable'));
        const signature=JSON.stringify([language,contacts.contacts.map(c=>[c.public_key,c.name])]);if(signature!==contactsSignature){contactsSignature=signature;const blank=document.createElement('option');blank.value='';blank.textContent=pText('remoteChoose');select.replaceChildren(blank,...contacts.contacts.map(contact=>{const option=document.createElement('option');option.value=contact.public_key;option.textContent=contact.name || contact.public_key.slice(0,16);return option}));if(selected && ![...select.options].some(o=>o.value===selected)){const option=document.createElement('option');option.value=selected;option.textContent=selected.slice(0,16);select.append(option)}select.value=selected}
      }
      renderKnown();
      await finishPendingOpen();
    }catch(error){if(current===version && error.name!=='AbortError'){known=[];kept={available:false,sites:[],pending:[]};renderKnown();state.textContent=error.message}}
    finally{if(current===version && !document.hidden && ['home','sites'].includes(activeArea))timer=setTimeout(refresh,saving()?2000:15000)}
  }
  async function toggleShare(item){
    if(busy || !operator())return;const stopping=shared.has(item.slug);if(!stopping && !window.confirm(pText('remoteConfirm',item.name || item.slug)))return;
    lock(true);try{await checked(await postSharing(root+(stopping?'/stop':'/share'),{slug:item.slug,...(stopping?{}:{confirmed:true})}));await refresh()}catch(error){state.textContent=error.message}finally{lock(false)}
  }
  function shareButton(item){const button=actionButton(pText(shared.has(item.slug)?'remoteUnshare':'remoteShare'),'peer-share');button.disabled=busy || !operator();return button}
  function squareButton(item){const button=actionButton(pText('squareManage'),'square-share');button.disabled=busy||!operator();return button}
  function renderSquare(){
    squareTitle.textContent=pText(squareItem.savedCopy?'squareCopyTitle':'squareTitle',squareItem.name||squareItem.slug);squareHelp.textContent=pText(squareItem.savedCopy?'squareCopyHelp':'squareHelp');squareLabel.textContent=pText('squareScope');squareSubmit.textContent=pText('squareShare');squareClose.textContent=pText('squareClose');
    const chosen=squareScope.value,signature=JSON.stringify([language,publicScopes]);if(squareScope.dataset.signature!==signature){const blank=document.createElement('option');blank.value='';blank.textContent=pText('squareChoose');squareScope.replaceChildren(blank,...publicScopes.map(scope=>{const option=document.createElement('option');option.value=scope;option.textContent=scope;return option}));squareScope.value=publicScopes.includes(chosen)?chosen:'';squareScope.dataset.signature=signature}
    squareScope.disabled=squareSubmit.disabled=busy||!publicAllowed||!publicScopes.length;squareGrants.replaceChildren();
    for(const grant of (squareItem.savedCopy?publicCopies.filter(copy=>copy.id===squareItem.id):publicShares.filter(grant=>grant.slug===squareItem.slug))){const line=document.createElement('p'),label=document.createElement('span'),stop=actionButton(pText('squareStop'),'square-stop');label.textContent=pText('squareActive',grant.scope);label.style.cssText='display:block;margin-bottom:8px';stop.className='mini-button';stop.disabled=busy;stop.addEventListener('click',()=>mutateSquare('stop',grant.scope));line.append(label,stop);squareGrants.append(line)}
    if(!publicScopes.length){const hint=document.createElement('p'),link=document.createElement('a');hint.textContent=pText('squareJoin');link.href='#messages';link.textContent=pText('squareMessages');link.addEventListener('click',()=>squareDialog.close());hint.append(document.createTextNode(' '),link);squareGrants.append(hint)}
  }
  function showSquare(item){squareItem=item;squareNote.textContent='';squareScope.value='';renderSquare();squareDialog.showModal();squareScope.focus();refresh()}
  async function mutateSquare(action,scope){
    if(busy||!operator()||!squareItem)return;
    if(action==='share'&&!window.confirm(pText(squareItem.savedCopy?'squareCopyConfirm':'squareConfirm',squareItem.name||squareItem.slug,scope)))return;
    lock(true);renderSquare();squareNote.textContent='';
    try{await checked(await postSharing(root+(squareItem.savedCopy?'/square-copies/':'/squares/')+action,{...(squareItem.savedCopy?{id:squareItem.id}:{slug:squareItem.slug}),scope,...(action==='share'?{confirmed:true}:{})}));await refresh();squareNote.textContent=pText(action==='share'?(squareItem.savedCopy?'squareCopyPublished':'squarePublished'):'squareStopped')}
    catch(error){squareNote.textContent=error.message}finally{lock(false);renderSquare()}
  }
  squareForm.addEventListener('submit',event=>{event.preventDefault();mutateSquare('share',squareScope.value)});squareClose.addEventListener('click',()=>squareDialog.close());
  document.addEventListener('visibilitychange',refresh);
  window.addEventListener('hashchange',()=>{if(!['home','sites'].includes(activeArea)){pendingOpen=null;openVersion++}});
  new MutationObserver(refresh).observe(document.documentElement,{attributes:true,attributeFilter:['lang']});
  window.beaconPeerSites={refresh,browse,shareButton,toggleShare,squareButton,showSquare,watchOpen};
  refresh().then(()=>window.beaconSites?.render());
})();
