(() => {
  const endpoint='/_beacon/api/safety',area=document.querySelector('#area-safety'),catalogs=new Map();
  const style=document.createElement('link');style.rel='stylesheet';style.href=new URL('safety.css',assetBase);document.head.append(style);
  const controls=document.createElement('section');controls.className='surface';
  const cautious=document.createElement('section');cautious.className='surface';
  const cautiousTitle=document.createElement('h2'),cautiousHelp=document.createElement('p'),cautiousState=document.createElement('p'),cautiousAction=document.createElement('button');
  cautiousState.id='safety-cautious-state';cautiousState.setAttribute('role','status');cautiousAction.id='safety-cautious';cautiousAction.type='button';cautiousAction.className='mini-button';cautious.append(cautiousTitle,cautiousHelp,cautiousState,cautiousAction);
  const title=document.createElement('h2'),intro=document.createElement('p'),state=document.createElement('p');state.id='safety-state';state.setAttribute('role','status');
  const identity=document.createElement('code');identity.id='safety-identity';
  const backup=document.createElement('button');backup.id='safety-backup';backup.type='button';backup.className='mini-button';
  const secret=document.createElement('section');secret.id='safety-secret';secret.hidden=true;
  const secretHelp=document.createElement('p'),code=document.createElement('textarea'),hide=document.createElement('button');code.id='safety-code';code.readOnly=true;code.autocomplete='off';code.spellcheck=false;code.rows=4;hide.type='button';hide.className='mini-button';secret.append(secretHelp,code,hide);
  const wipe=document.createElement('section');wipe.className='surface';
  const wipeTitle=document.createElement('h2'),wipeHelp=document.createElement('p'),limits=document.createElement('p'),form=document.createElement('form'),label=document.createElement('label'),confirmation=document.createElement('input'),remove=document.createElement('button');
  confirmation.id='safety-confirmation';confirmation.autocomplete='off';confirmation.spellcheck=false;confirmation.maxLength=32;label.htmlFor=confirmation.id;remove.id='safety-wipe';remove.type='submit';remove.className='mini-button';form.append(label,confirmation,remove);wipe.append(wipeTitle,wipeHelp,limits,form);
  const provider=document.createElement('section');provider.className='surface';
  const providerTitle=document.createElement('h2'),providerBody=document.createElement('p'),relay=document.createElement('p'),phones=document.createElement('p'),forward=document.createElement('p');provider.append(providerTitle,providerBody,relay,phones,forward);
  controls.append(title,intro,identity,backup,secret,state);area.replaceChildren(cautious,controls,wipe,provider);
  let words,snapshot,paths,busy=false,timer,note='',cautiousNote='',version=0,policyUntil=0;
  const say=(key,...args)=>(words?.[key] || key).replace(/\{(\d+)\}/g,(match,index)=>index<args.length?String(args[index]):match);
  const operator=()=>{try{return /^[a-f0-9]{64}$/i.test(sessionStorage.getItem('beacon.operator') || '')}catch{return false}};
  const terminal=()=>snapshot && ['completed','failed'].includes(snapshot.state);
  function clearSecret(){code.value='';secret.hidden=true}
  function render(){
    if(!words)return;title.textContent=say('title');intro.textContent=say('intro');backup.textContent=say('backup');secretHelp.textContent=say('secretHelp');code.setAttribute('aria-label',say('code'));hide.textContent=say('hide');wipeTitle.textContent=say('wipeTitle');wipeHelp.textContent=say('wipeHelp');limits.textContent=say('wipeLimits');label.textContent=say('typeConfirmation','WIPE BEACON');remove.textContent=say('wipe');providerTitle.textContent=say('providerTitle');providerBody.textContent=say('providerBody');relay.textContent=say('relay');phones.textContent=say('phones');forward.textContent=say('forward');
    identity.textContent=snapshot?.public_key || '';const allowed=operator() && snapshot?.available && snapshot.state==='ready' && !busy;
    cautiousTitle.textContent=say('cautiousTitle');cautiousHelp.textContent=say('cautiousHelp');
    const saved=paths?.saved_policy,active=paths?.policy;
    cautiousAction.textContent=say(saved?.cautious?'cautiousDisable':'cautiousEnable');cautiousAction.disabled=!allowed || !saved;
    cautiousState.textContent=cautiousNote || (!operator()?say('operatorOnly'):!paths?say('cautiousUnavailable'):say('cautiousState',saved?say(saved.cautious?'on':'off'):say('unknown'),say(active.cautious?'on':'off')));
    if(paths && !cautiousNote){if(saved && (saved.cautious!==active.cautious || saved.mode!==active.mode || saved.mailbox_only!==active.mailbox_only))cautiousState.textContent+=' '+say('cautiousPending');else if(active.cautious && paths.lan.connections+paths.internet.connections>0)cautiousState.textContent+=' '+say('cautiousClosing')}
    backup.disabled=!allowed;confirmation.disabled=!allowed;remove.disabled=!allowed || confirmation.value!=='WIPE BEACON';
    state.textContent=note || say(!operator()?'operatorOnly':!snapshot?.available?'unavailable':snapshot.state==='ready'?'ready':snapshot.state);
  }
  async function checked(response){if(!response.ok)throw new Error((await response.text()).slice(0,4096) || say('unavailable'));return response.json()}
  function valid(value){return value && typeof value.available==='boolean' && value.confirmation==='WIPE BEACON' && ['ready','stopping','wiping','completed','failed'].includes(value.state) && (!value.available || /^[a-f0-9]{64}$/.test(value.public_key || '')) && (value.state==='ready' || /^[a-f0-9]{32}$/.test(value.id || ''))}
  async function read(){const value=await checked(await apiFetch(endpoint,{cache:'no-store',signal:AbortSignal.timeout(5000)}));if(!valid(value))throw new Error(say('unavailable'));snapshot=value;return value}
  async function post(action,body){const status=await checked(await apiFetch('/_beacon/api/status',{cache:'no-store',signal:AbortSignal.timeout(5000)}));if(typeof status.csrf_token!=='string' || !status.csrf_token)throw new Error(say('unavailable'));const response=await apiFetch(endpoint+'/'+action,{method:'POST',headers:{'Content-Type':'application/json','X-Beacon-CSRF':status.csrf_token},body:JSON.stringify(body),signal:AbortSignal.timeout(5000)});return response.status===204?{}:checked(response)}
  function validPolicy(value){return value && ['automatic','internet','beacon'].includes(value.mode) && typeof value.cautious==='boolean' && typeof value.mailbox_only==='boolean' && (!value.cautious || value.mode==='beacon' && value.mailbox_only)}
  async function readPolicy(){try{const value=await checked(await apiFetch('/_beacon/api/network/paths',{cache:'no-store',signal:AbortSignal.timeout(5000)}));if(!validPolicy(value.policy) || value.saved_policy && !validPolicy(value.saved_policy) || ![value.lan,value.internet].every(item=>item && Number.isSafeInteger(item.connections) && item.connections>=0))throw new Error();paths=value}catch{paths=null}}
  async function refresh(){
    clearTimeout(timer);if(document.hidden || activeArea!=='safety'){clearSecret();return};const current=++version;
    try{if(!catalogs.has(language)){const value=await checked(await fetch(new URL('i18n/safety/'+language+'.json',assetBase),{credentials:'omit',redirect:'error',signal:AbortSignal.timeout(5000)}));catalogs.set(language,value)};words=catalogs.get(language);if(current!==version)return;
      if(!operator()){snapshot=null;paths=null;clearSecret();render();return};await read();if(snapshot.state==='ready')await readPolicy();if(current!==version)return;note='';if(snapshot.state!=='ready')clearSecret();
    }catch{if(snapshot?.state && snapshot.state!=='ready')note=say('unverifiedStop');else{snapshot=null;note=''}}
    finally{if(current===version){render();if(!terminal() && !document.hidden && activeArea==='safety')timer=setTimeout(refresh,snapshot && snapshot.state!=='ready'?250:performance.now()<policyUntil?500:5000)}}
  }
  backup.addEventListener('click',async()=>{if(busy || snapshot?.state!=='ready')return;busy=true;note='';render();try{const value=await post('backup',{});if(typeof value.code!=='string' || !/^nsec1[a-z0-9]{58}$/.test(value.code))throw new Error(say('unavailable'));code.value=value.code;value.code='';secret.hidden=false;code.focus();code.select()}catch(error){note=error.message}finally{busy=false;render()}});
  cautiousAction.addEventListener('click',async()=>{
    if(cautiousAction.disabled || !paths?.saved_policy)return;
    const enabled=!paths.saved_policy.cautious,requestLanguage=language;
    clearSecret();busy=true;cautiousNote='';render();
    try{
      await post('cautious',{enabled});
      if(paths)paths.saved_policy={mode:enabled?'beacon':paths.saved_policy?.mode || 'beacon',cautious:enabled,mailbox_only:enabled};
      policyUntil=performance.now()+10000;
    }catch(error){cautiousNote=requestLanguage===language?error.message:say('unavailable')}
    finally{busy=false;render();refresh()}
  });
  hide.addEventListener('click',clearSecret);confirmation.addEventListener('input',render);
  form.addEventListener('submit',async event=>{event.preventDefault();if(busy || confirmation.value!=='WIPE BEACON' || snapshot?.state!=='ready')return;clearSecret();busy=true;note='';render();try{const accepted=await post('wipe',{confirmation:confirmation.value});if(!/^[a-f0-9]{32}$/.test(accepted.id || ''))throw new Error(say('unavailable'));snapshot={...snapshot,state:'stopping',id:accepted.id};confirmation.value=''}catch(error){note=error.message}finally{busy=false;render();refresh()}});
  document.addEventListener('visibilitychange',()=>{clearSecret();refresh()});window.addEventListener('hashchange',()=>{clearSecret();refresh()});new MutationObserver(()=>{clearSecret();cautiousNote='';refresh()}).observe(document.documentElement,{attributes:true,attributeFilter:['lang']});
  window.beaconSafety={refresh};refresh();
})();
