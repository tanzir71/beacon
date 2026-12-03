// Focused source/shipped-renderer smoke; no browser, sockets or downloads.
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const assert = require('node:assert/strict');
const root = path.resolve(__dirname, '../..');
class Element {
  children = []; text = ''; value = ''; checked = false;
  constructor(tag = 'div') { this.tagName = tag.toUpperCase(); }
  setAttribute() {} addEventListener() {} after() {} remove() {}
  append(...nodes) { this.children.push(...nodes); }
  prepend(...nodes) { this.children.unshift(...nodes); }
  replaceChildren(...nodes) { this.children = nodes; }
  insertBefore(node) { this.children.push(node); }
  set textContent(value) { this.text = value; this.children = []; }
  get textContent() { return this.text + this.children.map(node => node.textContent).join('\n'); }
}
(async () => {
  for (const directory of ['source', 'modules']) {
    const catalog = JSON.parse(fs.readFileSync(path.join(root, 'internal/i18n/en.json'), 'utf8'));
    const words = Object.fromEntries(Object.entries(catalog).filter(([key]) => key.startsWith('seeds.')).map(([key, value]) => [key.slice(6), value]));
    const source = fs.readFileSync(path.join(root, 'internal/ui/dashboard', directory, 'seeds.js'), 'utf8');
    const hook = ';window.seedSmoke={validReview,entries};})();';
    assert.match(source, /\}\)\(\);?\s*$/);
    const runtime = { window: {}, document: { head: new Element(), body: new Element(), createElement: tag => new Element(tag), querySelector: () => new Element(), hidden: false }, URL, TextEncoder, AbortController, sessionStorage: { getItem: () => '' }, language: 'en', activeArea: 'network', assetBase: new URL('https://fixture.example/'), timestamp: String, setTimeout: () => 1, clearTimeout() {}, fetch: async () => ({ok: true, json: async () => words}) };
    vm.runInNewContext(source.replace(/\}\)\(\);?\s*$/, hook), runtime, {timeout: 1000});
    runtime.window.beaconSeeds.refresh();
    await new Promise(resolve => setImmediate(resolve));
    const resources = [
      {purpose:'runtime', name:'php', version:'8.3.33', os:'windows', arch:'amd64', url:'https://downloads.example/php.zip', sha256:'a'.repeat(64), max_bytes:67108864, redirects:['https://mirror.example/php.zip']},
      {purpose:'updates', name:'beacon', url:'https://api.example/latest', release_prefix:'https://releases.example/beacon/tag/', max_bytes:65536},
    ];
    const review = {key:'b'.repeat(64), digest:'c'.repeat(64), name:'Sources <review>', valid:true, expired:false, future:false, issued_at:1, expires_at:2000000000, signers:[{public_key:'d'.repeat(64),verified:true}], entries:[], resources};
    assert.equal(runtime.window.seedSmoke.validReview(review), true, directory);
    const parent = new Element();
    runtime.window.seedSmoke.entries(parent, [], [], [], resources);
    assert.equal(parent.children.length, 2, directory);
    for (const content of ['php 8.3.33 (windows/amd64)', resources[0].url, resources[0].sha256, resources[0].redirects[0], '67108864', resources[1].release_prefix]) assert.ok(parent.textContent.includes(content), `${directory}: missing reviewed binding ${content}`);
    const hasAnchor = node => node.tagName === 'A' || node.children.some(hasAnchor);
    assert.equal(hasAnchor(parent), false, 'review data became navigation');
    assert.equal(runtime.window.seedSmoke.validReview({...review, resources:[{...resources[0],sha256:''}]}), false);
    assert.equal(runtime.window.seedSmoke.validReview({...review, internet_endpoints:['wss://relay.example']}), false);
    assert.equal(runtime.window.seedSmoke.validReview({...review, internet_endpoints:null}), false);
    assert.equal(runtime.window.seedSmoke.validReview({...review, resources:[], internet_endpoints:['wss://relay.example']}), true, 'existing relay review changed');
  }
  process.stdout.write('Source and shipped signed-resource review smoke passed.\n');
})().catch(error => { process.stderr.write(`${error.stack}\n`); process.exitCode = 1; });
