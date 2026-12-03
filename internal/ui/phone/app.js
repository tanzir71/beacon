(() => {
  const copy = JSON.parse(document.querySelector('#phone-copy').content.textContent);
  const form = document.querySelector('#phone-join');
  const joined = document.querySelector('#phone-joined');
  const name = document.querySelector('#phone-name');
  const start = document.querySelector('#phone-start');
  const leave = document.querySelector('#phone-leave');
  const status = document.querySelector('#phone-status');
  let token = new URLSearchParams(location.hash.slice(1)).get('join') || '';
  history.replaceState(null, '', location.pathname + location.search);
  let session, busy = false;
  const endpoint = name => '/_beacon/phone/api/' + name;
  async function request(path, payload) {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 8000);
    try {
      const response = await fetch(endpoint(path), {credentials:'same-origin',cache:'no-store',redirect:'error',signal:controller.signal,
        ...(payload === undefined ? {} : {method:'POST',headers:{'Content-Type':'application/json','X-Beacon-Phone-CSRF':session?.csrf_token || ''},body:JSON.stringify(payload)})});
      if (!response.ok) throw new Error((await response.text()).trim() || copy.errorSession);
      return response.status === 204 ? undefined : response.json();
    } finally { clearTimeout(timeout); }
  }
  function render(value) {
    if (!value?.identity || !/^[a-f0-9]{64}$/.test(value.identity.public_key) || typeof value.identity.name !== 'string' || !Number.isSafeInteger(value.expires_at) || !Number.isSafeInteger(value.observed_at) || value.expires_at <= value.observed_at || typeof value.csrf_token !== 'string') throw new Error(copy.errorSession);
    session = value; form.hidden = true; joined.hidden = false;
    document.querySelector('#phone-identity').textContent = copy.joined.replace('{0}', value.identity.name);
    document.querySelector('#phone-key').textContent = value.identity.public_key;
    status.textContent = '';
  }
  function lock(value) {busy = value;start.disabled = value || !/^[A-Za-z0-9_-]{43}$/.test(token);name.disabled = leave.disabled = value;}
  form.addEventListener('submit', async event => {
    event.preventDefault(); if (busy) return;
    lock(true); status.textContent = copy.working;
    try {render(await request('join',{token,name:name.value.trim()}));token = '';name.value = '';}
    catch(error) {status.textContent = error.message;}
    finally {lock(false);}
  });
  leave.addEventListener('click', async () => {
    if (busy) return;lock(true);status.textContent = copy.working;
    try {await request('logout',{});session = undefined;token = '';joined.hidden = true;form.hidden = false;status.textContent = copy.errorInvite;}
    catch(error) {status.textContent = error.message;}
    finally {lock(false);}
  });
  lock(true);
  request('session').then(render).catch(() => {
    status.textContent = /^[A-Za-z0-9_-]{43}$/.test(token) ? '' : copy.errorInvite;
  }).finally(() => lock(false));
})();
