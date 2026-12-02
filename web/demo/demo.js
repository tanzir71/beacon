// Static sample-data adapter. This file is never embedded in the application.
(() => {
  'use strict';
  const root = new URL('./', document.currentScript.src);
  const nativeFetch = window.fetch.bind(window);
  if (location.hash.startsWith('#operator=')) history.replaceState(null, '', '#home');
  const strings = {
    en: {
      title: 'Demo with sample data',
      description: 'No messages leave this page. Changes reset on reload. Hosting controls are unavailable.',
      reset: 'Reset sample data',
      unavailable: 'This action needs the installed app and is unavailable in the demo.',
    },
    bn: {
      title: 'Sample data diye demo',
      description: 'Kono message ei page-er baire jay na. Reload korle poriborton muche jay. Hosting control ekhane chole na.',
      reset: 'Sample data abar shuru korun',
      unavailable: 'Ei kajer jonno install kora app lage. Demo-te eta kora jay na.',
    },
  };
  const copy = () => strings[document.documentElement.lang.startsWith('bn') ? 'bn' : 'en'];
  const unavailable = () => { document.querySelector('#demo-action-state').textContent = copy().unavailable; };
  const fixture = nativeFetch(new URL('fixtures.json', root), { credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer' }).then(async response => {
    if (!response.ok) throw new Error('Sample data unavailable');
    const value = await response.json();
    for (const site of value.apps) site.urls.path = new URL('site.html', root).href;
    return value;
  });
  const json = (value, status = 200) => new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' } });
  const refuse = () => new Response(copy().unavailable, { status: 403 });
  let sequence = 0;
  window.fetch = async (input, options) => {
    const request = new Request(input, options);
    if (request.signal.aborted) throw new DOMException('Aborted', 'AbortError');
    const url = new URL(request.url);
    if (request.method === 'GET' && url.origin === root.origin && ['_beacon/i18n/en.json', '_beacon/i18n/bn.json', '_beacon/i18n/paths/en.json', '_beacon/i18n/paths/bn.json', '_beacon/i18n/contacts/en.json', '_beacon/i18n/contacts/bn.json', '_beacon/i18n/seeds/en.json', '_beacon/i18n/seeds/bn.json', '_beacon/i18n/bundles/en.json', '_beacon/i18n/bundles/bn.json', '_beacon/i18n/drills/en.json', '_beacon/i18n/drills/bn.json', '_beacon/i18n/delivery/en.json', '_beacon/i18n/delivery/bn.json', '_beacon/i18n/lighthouse/en.json', '_beacon/i18n/lighthouse/bn.json'].some(name => url.href === new URL(name, root).href)) return nativeFetch(request);
    // Unknown and outside requests never reach a real server, even on the same
    // origin. Only sample data and the bundled language tables use native fetch.
    if (url.origin !== root.origin || !url.pathname.startsWith('/_beacon/api/')) return refuse();
    const data = await fixture;
    if (request.signal.aborted) throw new DOMException('Aborted', 'AbortError');
    const endpoint = url.pathname.slice('/_beacon/api/'.length);
    if (request.method === 'POST' && endpoint === 'messages') {
      if (data.messages.length >= 100) return new Response('Sample conversation is full. Reset the demo.', { status: 429 });
      let value;
      try { value = await request.json(); } catch { return new Response('Invalid sample message', { status: 400 }); }
      if (typeof value.body !== 'string' || !value.body.trim() || new TextEncoder().encode(value.body).length > 32768 || !/^[a-f0-9]{64}$/i.test(value.recipient)) return new Response('Invalid sample message', { status: 400 });
      const message = { id: `sample-${++sequence}`, from: data.people.identity.public_key, to: value.recipient, body: value.body, created_at: Math.floor(Date.now() / 1000), status: 'queued', path: '' };
      data.messages.push(message);
      return json(message, 202);
    }
    if (request.method !== 'GET') return refuse();
    if (endpoint === 'apps') return json(data.apps);
    if (endpoint === 'people') {
      const now = Math.floor(Date.now() / 1000);
      return json({ ...data.people, observed_at: now, people: data.people.people.map(person => ({ ...person, last_seen: now - person.age_seconds })) });
    }
    if (endpoint === 'messages') return json({ messages: data.messages.filter(message => message.from === url.searchParams.get('peer') || message.to === url.searchParams.get('peer')) });
    if (endpoint === 'status') return json(data.status);
    if (endpoint === 'urls') return json([{ kind: 'current', url: root.href }]);
    if (endpoint === 'addons') return json([]);
    return refuse();
  };
  // The static preview has no streaming connection or background network worker.
  window.EventSource = class extends EventTarget {
    static CONNECTING = 0;
    static OPEN = 1;
    static CLOSED = 2;
    constructor() { super(); this.readyState = 1; }
    close() { this.readyState = 2; }
  };
  window.open = () => { unavailable(); return null; };
  document.addEventListener('click', event => {
    const button = event.target.closest('[data-action="qr"]');
    const anchor = event.target.closest('a[href]');
    const url = anchor ? new URL(anchor.href, location.href) : null;
    if (button || url && (url.origin !== root.origin || url.pathname.includes('/_beacon/api/'))) {
      event.preventDefault();
      event.stopImmediatePropagation();
      unavailable();
    }
  }, true);
  const label = () => {
    document.querySelector('#demo-title').textContent = copy().title;
    document.querySelector('#demo-description').textContent = copy().description;
    document.querySelector('#demo-reset').textContent = copy().reset;
    document.querySelector('#demo-action-state').textContent = '';
    document.title = `Beacon — ${copy().title}`;
  };
  const disableQR = () => document.querySelectorAll('[data-action="qr"]').forEach(button => {
    button.disabled = true;
    button.title = copy().unavailable;
  });
  new MutationObserver(disableQR).observe(document.body, { childList: true, subtree: true });
  new MutationObserver(() => { label(); disableQR(); }).observe(document.documentElement, { attributes: true, attributeFilter: ['lang'] });
  document.querySelector('#demo-reset').addEventListener('click', () => location.reload());
  label();
})();
